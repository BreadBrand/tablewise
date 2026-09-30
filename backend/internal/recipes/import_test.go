package recipes

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestIsPubliclyRoutable(t *testing.T) {
	cases := []struct {
		name string
		ip   string
		want bool
	}{
		{"public IPv4", "93.184.216.34", true},
		{"loopback IPv4", "127.0.0.1", false},
		{"loopback IPv6", "::1", false},
		{"link-local IPv4", "169.254.169.254", false}, // cloud metadata endpoint
		{"private class A", "10.0.0.5", false},
		{"private class B", "172.16.0.5", false},
		{"private class C", "192.168.1.5", false},
		{"unspecified", "0.0.0.0", false},
		{"this-network 0.0.0.0/8", "0.1.2.3", false},
		{"carrier-grade NAT low edge", "100.64.0.0", false},
		{"carrier-grade NAT", "100.100.100.200", false}, // Alibaba Cloud metadata lives here
		{"carrier-grade NAT high edge", "100.127.255.255", false},
		{"just below carrier-grade NAT", "100.63.255.255", true},
		{"just above carrier-grade NAT", "100.128.0.0", true},
		{"benchmarking 198.18.0.0/15", "198.18.0.1", false},
		{"IETF protocol assignments", "192.0.0.8", false},
		{"multicast IPv4", "224.0.0.1", false},
		{"multicast IPv6", "ff02::1", false},
		{"reserved/broadcast", "255.255.255.255", false},
		{"IPv4-mapped loopback", "::ffff:127.0.0.1", false},
		{"IPv4-mapped private", "::ffff:10.0.0.1", false},
		{"IPv4-mapped carrier-grade NAT", "::ffff:100.64.0.1", false},
		{"IPv6 unique-local", "fd12:3456::1", false},
		{"IPv6 link-local", "fe80::1", false},
		{"public IPv6", "2606:4700:4700::1111", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ip := net.ParseIP(c.ip)
			if ip == nil {
				t.Fatalf("failed to parse test IP %q", c.ip)
			}
			got := isPubliclyRoutable(ip)
			if got != c.want {
				t.Errorf("isPubliclyRoutable(%q) = %v, want %v", c.ip, got, c.want)
			}
		})
	}
}

func TestValidateImportURL(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"https url", "https://example.com/recipe", false},
		{"http url", "http://example.com/recipe", false},
		{"file scheme rejected", "file:///etc/passwd", true},
		{"ftp scheme rejected", "ftp://example.com/recipe", true},
		{"no scheme rejected", "example.com/recipe", true},
		{"empty rejected", "", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := validateImportURL(c.url)
			if (err != nil) != c.wantErr {
				t.Errorf("validateImportURL(%q) err = %v, wantErr %v", c.url, err, c.wantErr)
			}
		})
	}
}

func TestParseIngredientLine(t *testing.T) {
	cases := []struct {
		name         string
		line         string
		wantQuantity float64
		wantUnit     string
		wantName     string
	}{
		{
			name:         "quantity, unit, name",
			line:         "2 cups all-purpose flour",
			wantQuantity: 2,
			wantUnit:     "cup",
			wantName:     "all-purpose flour",
		},
		{
			name:         "fraction quantity",
			line:         "1/2 teaspoon salt",
			wantQuantity: 0.5,
			wantUnit:     "teaspoon",
			wantName:     "salt",
		},
		{
			name:         "mixed number quantity",
			line:         "1 1/2 cups sugar",
			wantQuantity: 1.5,
			wantUnit:     "cup",
			wantName:     "sugar",
		},
		{
			name:         "tbsp normalizes to tbls, not the retired tablespoon unit",
			line:         "1 tbsp olive oil",
			wantQuantity: 1,
			wantUnit:     "tbls",
			wantName:     "olive oil",
		},
		{
			name:         "no recognized unit falls back to each",
			line:         "3 large eggs",
			wantQuantity: 3,
			wantUnit:     "each",
			wantName:     "large eggs",
		},
		{
			name:         "no leading quantity defaults to 1",
			line:         "Salt to taste",
			wantQuantity: 1,
			wantUnit:     "each",
			wantName:     "Salt to taste",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseIngredientLine(c.line)
			if got.Quantity != c.wantQuantity {
				t.Errorf("Quantity = %v, want %v", got.Quantity, c.wantQuantity)
			}
			if got.Unit != c.wantUnit {
				t.Errorf("Unit = %q, want %q", got.Unit, c.wantUnit)
			}
			if got.IngredientName != c.wantName {
				t.Errorf("IngredientName = %q, want %q", got.IngredientName, c.wantName)
			}
		})
	}
}

func TestExtractJSONLDRecipe_BareRecipeObject(t *testing.T) {
	htmlBody := []byte(`<html><head><script type="application/ld+json">
	{
		"@context": "https://schema.org/",
		"@type": "Recipe",
		"name": "Test Pancakes",
		"recipeYield": "4 servings",
		"recipeIngredient": ["2 cups flour", "1 cup milk"],
		"recipeInstructions": ["Mix.", "Fry."]
	}
	</script></head><body></body></html>`)

	parsed, err := extractJSONLDRecipe(htmlBody)
	if err != nil {
		t.Fatalf("extractJSONLDRecipe returned error: %v", err)
	}
	if parsed.Name != "Test Pancakes" {
		t.Errorf("Name = %q, want %q", parsed.Name, "Test Pancakes")
	}
	if len(parsed.Ingredients) != 2 {
		t.Fatalf("Ingredients = %v, want 2 entries", parsed.Ingredients)
	}
	if len(parsed.Instructions) != 2 {
		t.Fatalf("Instructions = %v, want 2 entries", parsed.Instructions)
	}
	if parsed.Servings != 4 {
		t.Errorf("Servings = %d, want 4", parsed.Servings)
	}
}

func TestExtractJSONLDRecipe_GraphWrapped(t *testing.T) {
	htmlBody := []byte(`<html><head><script type="application/ld+json">
	{
		"@context": "https://schema.org/",
		"@graph": [
			{"@type": "WebSite", "name": "Some Site"},
			{
				"@type": "Recipe",
				"name": "Graph Recipe",
				"recipeIngredient": ["1 egg"],
				"recipeInstructions": [{"@type": "HowToStep", "text": "Boil the egg."}]
			}
		]
	}
	</script></head><body></body></html>`)

	parsed, err := extractJSONLDRecipe(htmlBody)
	if err != nil {
		t.Fatalf("extractJSONLDRecipe returned error: %v", err)
	}
	if parsed.Name != "Graph Recipe" {
		t.Errorf("Name = %q, want %q", parsed.Name, "Graph Recipe")
	}
	if len(parsed.Instructions) != 1 || parsed.Instructions[0] != "Boil the egg." {
		t.Errorf("Instructions = %v, want [\"Boil the egg.\"]", parsed.Instructions)
	}
}

func TestExtractJSONLDRecipe_NoRecipeFound(t *testing.T) {
	htmlBody := []byte(`<html><head><script type="application/ld+json">
	{"@type": "WebSite", "name": "Not a recipe site"}
	</script></head><body>No recipe here</body></html>`)

	_, err := extractJSONLDRecipe(htmlBody)
	if err == nil {
		t.Fatal("expected an error when no Recipe JSON-LD is present, got nil")
	}
}

func TestExtractJSONLDRecipe_NoJSONLDAtAll(t *testing.T) {
	htmlBody := []byte(`<html><body><p>Just a plain page.</p></body></html>`)

	_, err := extractJSONLDRecipe(htmlBody)
	if err == nil {
		t.Fatal("expected an error when there's no JSON-LD script at all, got nil")
	}
}

// TestFetchAndParseRecipe_Integration exercises the real fetch path against a
// local httptest server. Loopback is blocked by isPubliclyRoutable in
// production, so this test injects an allow-loopback override that only
// exists for tests -- see newImporterForTest.
func TestFetchAndParseRecipe_Integration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><script type="application/ld+json">
		{
			"@type": "Recipe",
			"name": "Integration Pancakes",
			"recipeYield": "2",
			"recipeIngredient": ["2 cups flour", "1 tablespoon sugar"],
			"recipeInstructions": "Mix and cook."
		}
		</script></head></html>`))
	}))
	defer server.Close()

	imp := newImporterForTest()
	input, err := imp.fetchAndParseRecipe(t.Context(), server.URL)
	if err != nil {
		t.Fatalf("fetchAndParseRecipe returned error: %v", err)
	}
	if input.Title != "Integration Pancakes" {
		t.Errorf("Title = %q, want %q", input.Title, "Integration Pancakes")
	}
	if input.Servings != 2 {
		t.Errorf("Servings = %d, want 2", input.Servings)
	}
	if len(input.Ingredients) != 2 {
		t.Fatalf("Ingredients = %v, want 2 entries", input.Ingredients)
	}
	if len(input.MealTypes) == 0 {
		t.Error("expected a default meal type to be assigned")
	}
}

func TestFetchAndParseRecipe_NoRecipeReturnsNotFoundError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body>no recipe here</body></html>`))
	}))
	defer server.Close()

	imp := newImporterForTest()
	_, err := imp.fetchAndParseRecipe(t.Context(), server.URL)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !isErrNoRecipeFound(err) {
		t.Errorf("expected ErrNoRecipeFound, got %v", err)
	}
}

func TestFetchAndParseRecipe_BlocksPrivateIPInProduction(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`<html></html>`))
	}))
	defer server.Close()

	imp := newImporter() // production importer, no loopback override
	_, err := imp.fetchAndParseRecipe(t.Context(), server.URL)
	if !errors.Is(err, ErrFetchFailed) {
		t.Fatalf("error = %v, want ErrFetchFailed", err)
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("the loopback server received %d request(s); the connection must be refused before any request is sent", got)
	}
}
