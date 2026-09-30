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

// ErrFetchFailed covers every way fetching the target URL can fail --
// network error, timeout, non-2xx status, disallowed scheme, a private/
// internal IP, or an oversized response. These are deliberately collapsed
// into one error and one user-facing message: distinguishing a
// blocked-private-IP response from a plain timeout would let a caller probe
// the server's internal network by comparing error messages (an SSRF
// oracle), and none of the distinctions help the user do anything different
// anyway.
var ErrFetchFailed = errors.New("could not fetch the page")

// ErrNoRecipeFound means the page fetched successfully but no schema.org
// Recipe JSON-LD was found on it (FR10) -- unlike ErrFetchFailed, this is
// safe to describe specifically since it reveals nothing about network
// topology.
var ErrNoRecipeFound = errors.New("no recipe found on that page")

func isErrFetchFailed(err error) bool   { return errors.Is(err, ErrFetchFailed) }
func isErrNoRecipeFound(err error) bool { return errors.Is(err, ErrNoRecipeFound) }

const (
	fetchTimeout      = 5 * time.Second
	maxResponseBytes  = 2 * 1024 * 1024 // 2MB
	defaultImportUnit = "each"
)

var defaultMealTypeIfUnknown = []string{"dinner"}

// importer fetches and parses a recipe URL into a CreateInput. It's a
// struct (rather than free functions) so tests can construct a variant that
// skips the private-IP block -- production code always goes through
// newImporter, never newImporterForTest.
type importer struct {
	client          *http.Client
	allowPrivateIPs bool
}

func newImporter() *importer {
	return &importer{client: newSafeHTTPClient(false)}
}

// newImporterForTest builds an importer that allows loopback/private targets,
// used only so tests can point at an httptest.Server (which listens on
// 127.0.0.1). Production wiring (NewService's caller) must never use this.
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
			// Re-resolve to the specific IP we validated, rather than the
			// hostname, so the connection can't be re-routed to a different
			// (internal) address between validation and dial (DNS rebinding).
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

// blockedRanges are IPv4 ranges the standard library's classifiers miss but
// that never belong to a public web server. 100.64.0.0/10 (carrier-grade NAT)
// matters most: some clouds serve instance metadata from it.
var blockedRanges = mustParseCIDRs(
	"0.0.0.0/8",     // "this network"
	"100.64.0.0/10", // carrier-grade NAT
	"192.0.0.0/24",  // IETF protocol assignments
	"198.18.0.0/15", // benchmarking
	"240.0.0.0/4",   // reserved, includes the 255.255.255.255 broadcast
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

// isPubliclyRoutable reports whether ip is safe to let the server connect
// to on a user's behalf -- false for loopback, link-local (this covers the
// 169.254.169.254 cloud metadata endpoint too), unspecified, multicast,
// RFC1918/unique-local private ranges, and the special-purpose IPv4 ranges
// in blockedRanges. IPv4-mapped IPv6 addresses are judged as their IPv4 form.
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

// validateImportURL restricts the scheme to http/https, rejecting file://,
// ftp://, and anything else before any network activity happens.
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

// fetchAndParseRecipe fetches rawURL and turns its schema.org Recipe
// JSON-LD (if any) into a CreateInput ready to hand to Service.create. It
// never returns a partially-populated CreateInput on error.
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

// jsonLDRecipe holds the fields extracted from a schema.org Recipe object,
// before conversion into the app's own CreateInput shape.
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

// inferMealTypes matches schema.org's freeform recipeCategory against the
// app's fixed meal-type vocabulary. Real-world Recipe JSON-LD has nothing
// closer to a structured meal-type tag than this, so it's a best-effort
// heuristic -- like an imported ingredient line, the user can adjust it
// afterward via the normal edit flow (FR8), matching FR9's own contract
// (extract what's parseable, don't block the import over the rest).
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

// extractJSONLDRecipe scans htmlBody for <script type="application/ld+json">
// blocks and returns the first schema.org Recipe object found, whether it's
// a bare top-level object or nested inside an "@graph" array. Returns
// ErrNoRecipeFound if no such block parses into a Recipe.
func extractJSONLDRecipe(htmlBody []byte) (jsonLDRecipe, error) {
	blocks := findJSONLDBlocks(htmlBody)
	for _, block := range blocks {
		if recipe, ok := recipeFromJSONLDBlock(block); ok {
			return recipe, nil
		}
	}
	return jsonLDRecipe{}, fmt.Errorf("%w", ErrNoRecipeFound)
}

// findJSONLDBlocks walks the HTML token stream and returns the raw text
// content of every <script type="application/ld+json"> element.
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

// recipeFromJSONLDBlock decodes a single JSON-LD block's text and, if it
// contains a schema.org Recipe (bare or inside "@graph"), returns it.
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

// flattenJSONLDNodes returns every node worth checking for @type "Recipe":
// the root itself, plus anything nested in an "@graph" array (a common
// pattern for sites that emit multiple JSON-LD entities on one page).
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

// instructionsField handles the three shapes schema.org allows for
// recipeInstructions: a single string, a list of strings, or a list of
// HowToStep objects (using their "text" field). Nested HowToSection groups
// aren't unpacked -- out of scope for a first pass, same reasoning as the
// ingredient-line parser below not needing to be exhaustive.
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

// parseServings pulls the first integer out of recipeYield, which
// schema.org allows as a plain number, a string ("4 servings"), or a list.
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

// parseIngredientLine splits a free-text schema.org recipeIngredient string
// (e.g. "2 cups all-purpose flour") into quantity/unit/name. This is a
// lightweight heuristic, not a general recipe-text parser (that's a
// separate, larger effort -- see docs/roadmap.md's paste-and-parse
// importer idea): it only needs to be good enough that the common case
// comes in usable, since the result is an ordinary recipe the importing
// user owns and can fix via the existing edit flow (FR8) same as any
// manually-entered recipe.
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

// parseQuantityText handles a plain integer/decimal ("2", "1.5"), a simple
// fraction ("1/2"), or a mixed number ("1 1/2").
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
