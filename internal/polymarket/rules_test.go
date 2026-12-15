package polymarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchMarketRules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("condition_ids") != "0xabc" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"description":      "This market resolves to Yes if it happens.",
			"resolutionSource": "https://example.com/result",
		}})
	}))
	defer srv.Close()

	c := NewClient()
	c.GammaBase = srv.URL
	got, err := c.FetchMarketRules(context.Background(), "0xabc")
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "This market resolves to Yes if it happens." || got.ResolutionSource != "https://example.com/result" {
		t.Fatalf("%+v", got)
	}
	if _, err := c.FetchMarketRules(context.Background(), "  "); err == nil {
		t.Fatal("empty condition")
	}
}
