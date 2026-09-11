package recipes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestCreateHandler_PersistsAttributionNameAndURL(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]interface{}{
		"title":           "Pancakes",
		"instructions":    []string{"Mix and fry."},
		"servings":        4,
		"mealTypes":       []string{"breakfast"},
		"attributionName": "EatingWell",
		"attributionUrl":  "https://example.com/pancakes",
		"ingredients": []map[string]interface{}{
			{"ingredientName": "flour", "quantity": 2, "unit": "cup"},
		},
	})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}

	var resp recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	cleanupRecipe(t, testPool(t), uuid.MustParse(resp.ID))

	if resp.AttributionName == nil || *resp.AttributionName != "EatingWell" {
		t.Errorf("AttributionName = %v, want EatingWell", resp.AttributionName)
	}
	if resp.AttributionURL == nil || *resp.AttributionURL != "https://example.com/pancakes" {
		t.Errorf("AttributionURL = %v, want https://example.com/pancakes", resp.AttributionURL)
	}
}

func TestCreateHandler_AttributionOmittedIsNil(t *testing.T) {
	handler, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]interface{}{
		"title":        "No Credit",
		"instructions": []string{"Mix and fry."},
		"servings":     4,
		"mealTypes":    []string{"breakfast"},
		"ingredients": []map[string]interface{}{
			{"ingredientName": "flour", "quantity": 2, "unit": "cup"},
		},
	})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/recipes", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	var resp recipeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	cleanupRecipe(t, testPool(t), uuid.MustParse(resp.ID))

	if resp.AttributionName != nil {
		t.Errorf("AttributionName = %v, want nil", resp.AttributionName)
	}
}
