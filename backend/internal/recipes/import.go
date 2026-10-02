package recipes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var ErrFetchFailed = errors.New("could not fetch the page")

var ErrNoRecipeFound = errors.New("no recipe found on that page")

func isErrFetchFailed(err error) bool   { return errors.Is(err, ErrFetchFailed) }
func isErrNoRecipeFound(err error) bool { return errors.Is(err, ErrNoRecipeFound) }

const (
	fetchTimeout      = 5 * time.Second
	maxResponseBytes  = 2 * 1024 * 1024
	defaultImportUnit = "each"
)

var defaultMealTypeIfUnknown = []string{"dinner"}

type importer struct {
	client          *http.Client
	allowPrivateIPs bool
}

func newImporter() *importer {
	return &importer{client: newSafeHTTPClient(false)}
}

func newImporterForTest() *importer {
	return &importer{client: newSafeHTTPClient(true), allowPrivateIPs: true}
}

func newSafeHTTPClient(allowPrivateIPs bool) *http.Client {
	dialer := &net.Dialer{Timeout: fetchTimeout}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			var chosen net.IP
			for _, ip := range ips {
				if allowPrivateIPs || isPubliclyRoutable(ip) {
					chosen = ip
					break
				}
			}
			if chosen == nil {
				return nil, fmt.Errorf("%w: target does not resolve to a publicly routable address", ErrFetchFailed)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(chosen.String(), port))
		},
	}
	return &http.Client{
		Timeout:   fetchTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("%w: too many redirects", ErrFetchFailed)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("%w: redirected to a disallowed scheme", ErrFetchFailed)
			}
			return nil
		},
	}
}

var blockedRanges = mustParseCIDRs(
	"0.0.0.0/8",
	"100.64.0.0/10",
	"192.0.0.0/24",
	"198.18.0.0/15",
	"240.0.0.0/4",
)

func mustParseCIDRs(cidrs ...string) []*net.IPNet {
	nets := make([]*net.IPNet, len(cidrs))
	for i, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		nets[i] = n
	}
	return nets
}

func isPubliclyRoutable(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() || ip.IsPrivate() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		for _, n := range blockedRanges {
			if n.Contains(v4) {
				return false
			}
		}
	}
	return true
}

func validateImportURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, fmt.Errorf("%w: URL is required", ErrValidation)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: not a valid URL", ErrValidation)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w: only http/https URLs are supported", ErrValidation)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("%w: not a valid URL", ErrValidation)
	}
	return u, nil
}

func (imp *importer) fetchAndParseRecipe(ctx context.Context, rawURL string) (CreateInput, error) {
	u, err := validateImportURL(rawURL)
	if err != nil {
		return CreateInput{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return CreateInput{}, fmt.Errorf("%w: %v", ErrFetchFailed, err)
	}

	resp, err := imp.client.Do(req)
	if err != nil {
		return CreateInput{}, fmt.Errorf("%w: %v", ErrFetchFailed, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CreateInput{}, fmt.Errorf("%w: unexpected status %d", ErrFetchFailed, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return CreateInput{}, fmt.Errorf("%w: %v", ErrFetchFailed, err)
	}
	if len(body) > maxResponseBytes {
		return CreateInput{}, fmt.Errorf("%w: response too large", ErrFetchFailed)
	}

	parsed, err := extractJSONLDRecipe(body)
	if err != nil {
		return CreateInput{}, err
	}

	return parsed.toCreateInput(), nil
}

type jsonLDRecipe struct {
	Name         string
	Servings     int
	Ingredients  []string
	Instructions []string
	Category     string
}

func (p jsonLDRecipe) toCreateInput() CreateInput {
	ingredients := make([]IngredientInput, len(p.Ingredients))
	for i, line := range p.Ingredients {
		ing := parseIngredientLine(line)
		ingredients[i] = IngredientInput(ing)
	}

	servings := p.Servings
	if servings <= 0 {
		servings = 1
	}

	return CreateInput{
		Title:        p.Name,
		Instructions: p.Instructions,
		Servings:     servings,
		MealTypes:    inferMealTypes(p.Category),
		Ingredients:  ingredients,
	}
}

var mealTypeKeywords = []string{"breakfast", "lunch", "dinner", "snack"}

func inferMealTypes(category string) []string {
	lower := strings.ToLower(category)
	var matches []string
	for _, mt := range mealTypeKeywords {
		if strings.Contains(lower, mt) {
			matches = append(matches, mt)
		}
	}
	if len(matches) == 0 {
		return defaultMealTypeIfUnknown
	}
	return matches
}

func extractJSONLDRecipe(htmlBody []byte) (jsonLDRecipe, error) {
	blocks := findJSONLDBlocks(htmlBody)
	for _, block := range blocks {
		if recipe, ok := recipeFromJSONLDBlock(block); ok {
			return recipe, nil
		}
	}
	return jsonLDRecipe{}, fmt.Errorf("%w", ErrNoRecipeFound)
}

func findJSONLDBlocks(htmlBody []byte) []string {
	var blocks []string
	tokenizer := html.NewTokenizer(bytes.NewReader(htmlBody))
	inJSONLDScript := false

	for {
		tt := tokenizer.Next()
		switch tt {
		case html.ErrorToken:
			return blocks
		case html.StartTagToken:
			token := tokenizer.Token()
			if token.Data == "script" && isJSONLDScriptTag(token) {
				inJSONLDScript = true
			}
		case html.EndTagToken:
			token := tokenizer.Token()
			if token.Data == "script" {
				inJSONLDScript = false
			}
		case html.TextToken:
			if inJSONLDScript {
				blocks = append(blocks, string(tokenizer.Text()))
			}
		}
	}
}

func isJSONLDScriptTag(token html.Token) bool {
	for _, attr := range token.Attr {
		if attr.Key == "type" && strings.EqualFold(attr.Val, "application/ld+json") {
			return true
		}
	}
	return false
}

var recipeYieldNumberRe = regexp.MustCompile(`\d+`)

func recipeFromJSONLDBlock(text string) (jsonLDRecipe, bool) {
	var raw interface{}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return jsonLDRecipe{}, false
	}

	for _, candidate := range flattenJSONLDNodes(raw) {
		obj, ok := candidate.(map[string]interface{})
		if !ok {
			continue
		}
		if !isRecipeType(obj["@type"]) {
			continue
		}
		return jsonLDRecipe{
			Name:         stringField(obj["name"]),
			Servings:     parseServings(obj["recipeYield"]),
			Ingredients:  stringListField(obj["recipeIngredient"]),
			Instructions: instructionsField(obj["recipeInstructions"]),
			Category:     stringField(obj["recipeCategory"]),
		}, true
	}
	return jsonLDRecipe{}, false
}

func flattenJSONLDNodes(raw interface{}) []interface{} {
	nodes := []interface{}{raw}
	if obj, ok := raw.(map[string]interface{}); ok {
		if graph, ok := obj["@graph"].([]interface{}); ok {
			nodes = append(nodes, graph...)
		}
	}
	return nodes
}

func isRecipeType(v interface{}) bool {
	switch t := v.(type) {
	case string:
		return t == "Recipe"
	case []interface{}:
		for _, item := range t {
			if s, ok := item.(string); ok && s == "Recipe" {
				return true
			}
		}
	}
	return false
}

func stringField(v interface{}) string {
	s, _ := v.(string)
	return s
}

func stringListField(v interface{}) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []interface{}:
		result := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				result = append(result, s)
			}
		}
		return result
	}
	return nil
}

func instructionsField(v interface{}) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []interface{}:
		result := make([]string, 0, len(t))
		for _, item := range t {
			switch step := item.(type) {
			case string:
				if strings.TrimSpace(step) != "" {
					result = append(result, step)
				}
			case map[string]interface{}:
				if text := stringField(step["text"]); strings.TrimSpace(text) != "" {
					result = append(result, text)
				}
			}
		}
		return result
	}
	return nil
}

func parseServings(v interface{}) int {
	var text string
	switch t := v.(type) {
	case float64:
		return int(t)
	case string:
		text = t
	case []interface{}:
		if len(t) > 0 {
			text = stringField(t[0])
		}
	}
	match := recipeYieldNumberRe.FindString(text)
	if match == "" {
		return 0
	}
	n, err := strconv.Atoi(match)
	if err != nil {
		return 0
	}
	return n
}

var (
	ingredientQuantityRe = regexp.MustCompile(`^\s*(\d+\s+\d+/\d+|\d+/\d+|\d+(\.\d+)?)\s*`)
	unitWords            = map[string]string{
		"cup": "cup", "cups": "cup",
		"tablespoon": "tbls", "tablespoons": "tbls", "tbsp": "tbls", "tbls": "tbls",
		"teaspoon": "teaspoon", "teaspoons": "teaspoon", "tsp": "teaspoon",
		"ounce": "ounce", "ounces": "ounce", "oz": "ounce",
		"pound": "pound", "pounds": "pound", "lb": "pound", "lbs": "pound",
		"gram": "gram", "grams": "gram", "g": "gram",
		"kilogram": "kilogram", "kilograms": "kilogram", "kg": "kilogram",
		"liter": "liter", "liters": "liter", "l": "liter",
		"milliliter": "milliliter", "milliliters": "milliliter", "ml": "milliliter",
		"pint": "pint", "pints": "pint",
		"quart": "quart", "quarts": "quart",
		"gallon": "gallon", "gallons": "gallon",
		"clove": "clove", "cloves": "clove",
		"slice": "slice", "slices": "slice",
		"can": "can", "cans": "can",
		"stick": "stick", "sticks": "stick",
		"pinch": "pinch", "pinches": "pinch",
		"dash": "dash", "dashes": "dash",
		"bunch": "bunch", "bunches": "bunch",
		"head": "head", "heads": "head",
	}
)

func parseIngredientLine(line string) IngredientInput {
	trimmed := strings.TrimSpace(line)

	quantity := 1.0
	rest := trimmed
	if match := ingredientQuantityRe.FindString(trimmed); match != "" {
		if q, ok := parseQuantityText(strings.TrimSpace(match)); ok {
			quantity = q
			rest = strings.TrimSpace(trimmed[len(match):])
		}
	}

	unit := defaultImportUnit
	name := rest
	firstWord, remainder := splitFirstWord(rest)
	if canonical, ok := unitWords[strings.ToLower(strings.Trim(firstWord, ","))]; ok {
		unit = canonical
		name = strings.TrimSpace(remainder)
	}

	if name == "" {
		name = trimmed
	}

	return IngredientInput{
		Quantity:       quantity,
		Unit:           unit,
		IngredientName: name,
	}
}

func splitFirstWord(s string) (first, remainder string) {
	fields := strings.SplitN(s, " ", 2)
	if len(fields) == 0 {
		return "", ""
	}
	if len(fields) == 1 {
		return fields[0], ""
	}
	return fields[0], fields[1]
}

func parseQuantityText(text string) (float64, bool) {
	if strings.Contains(text, " ") {
		parts := strings.SplitN(text, " ", 2)
		whole, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		frac, ok := parseFraction(parts[1])
		if !ok {
			return 0, false
		}
		return float64(whole) + frac, true
	}
	if strings.Contains(text, "/") {
		return parseFraction(text)
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseFraction(text string) (float64, bool) {
	parts := strings.SplitN(text, "/", 2)
	if len(parts) != 2 {
		return 0, false
	}
	num, err1 := strconv.Atoi(parts[0])
	den, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || den == 0 {
		return 0, false
	}
	return float64(num) / float64(den), true
}
