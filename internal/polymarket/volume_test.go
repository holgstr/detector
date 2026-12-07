package polymarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchMarketVolume(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("condition_ids") != "0xabc" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"volume24hr":     12400,
			"volume24hrClob": 1,
			"volume1wk":      0,
			"volume1wkClob":  800000,
			"volume1mo":      3.4e6,
			"volume1yr":      1.2e9,
			"volumeNum":      0,
			"volume":         "2000000000",
			"volumeClob":     9,
		}})
	}))
	defer srv.Close()

	c := NewClient()
	c.GammaBase = srv.URL
	got, err := c.FetchMarketVolume(context.Background(), "0xabc")
	if err != nil {
		t.Fatal(err)
	}
	if got.Day != 12400 || got.Week != 800000 || got.Month != 3.4e6 || got.Year != 1.2e9 || got.All != 2e9 {
		t.Fatalf("%+v", got)
	}
	if _, err := c.FetchMarketVolume(context.Background(), "  "); err == nil {
		t.Fatal("empty condition")
	}
}
