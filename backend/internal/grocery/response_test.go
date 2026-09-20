package grocery

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestToListResponse_IncludesStalenessFlags(t *testing.T) {
	cases := []struct {
		name        string
		stale, auto bool
	}{
		{"fresh", false, false},
		{"stale", true, false},
		{"stale and auto-regenerating", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(toListResponse(List{
				ID: uuid.New(), GeneratedAt: time.Now(), Status: "unresolved", Items: []Item{},
				Stale: tc.stale, AutoRegenerate: tc.auto,
			}))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got["stale"] != tc.stale || got["autoRegenerate"] != tc.auto {
				t.Errorf("stale=%v autoRegenerate=%v, want %v and %v (fields must always be present)",
					got["stale"], got["autoRegenerate"], tc.stale, tc.auto)
			}
		})
	}
}
