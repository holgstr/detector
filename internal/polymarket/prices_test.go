package polymarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchYesPriceHistory(t *testing.T) {
	gamma := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("condition_ids") != "0xabc" {
			t.Errorf("condition %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode([]gammaMarket{{
			ConditionID:  "0xabc",
			Question:     "Will it happen?",
			Outcomes:     `["Yes","No"]`,
			ClobTokenIDs: `["yes-token","no-token"]`,
			Active:       true,
		}})
	}))
	defer gamma.Close()

	var pages int
	data := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/prices-history" {
			t.Errorf("path %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("token_id") != "yes-token" {
			t.Errorf("token %s", q.Get("token_id"))
		}
		if q.Get("start") != "1000" || q.Get("end") != "5001" {
			t.Errorf("window %s", r.URL.RawQuery)
		}
		pages++
		if q.Get("cursor") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"timestamp": 4000, "price": 0.42, "resolution_seconds": 60},
					{"timestamp": 900, "price": 0.10},
					{"timestamp": 3000, "price": 1.4},
				},
				"pagination": map[string]any{"has_more": true, "next_cursor": "page-2"},
			})
			return
		}
		if q.Get("cursor") != "page-2" {
			t.Errorf("cursor %s", q.Get("cursor"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"timestamp": 2000, "price": 0.40},
			},
			"pagination": map[string]any{"has_more": false, "next_cursor": nil},
		})
	}))
	defer data.Close()

	c := NewClient()
	c.GammaBase = gamma.URL
	c.DataBase = data.URL
	h, err := c.FetchYesPriceHistory(context.Background(), "0xabc", 1000, 5000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if pages != 2 {
		t.Fatalf("pages %d", pages)
	}
	if h.Outcome != "Yes" || h.TokenID != "yes-token" {
		t.Fatalf("%+v", h)
	}
	if len(h.Points) != 2 || h.Points[0].Time != 2000 || h.Points[1].Price != 0.42 {
		t.Fatalf("%+v", h.Points)
	}
}

func TestPriceHistoryQueryWindows(t *testing.T) {
	short := priceHistoryQuery("tok", 1_000, 1_000+10*24*3600)
	if short.Get("interval") != "" || short.Get("start") != "1000" {
		t.Fatalf("short %+v", short)
	}
	month := priceHistoryQuery("tok", 0, 20*24*3600)
	if month.Get("interval") != "1m" || month.Get("start") != "" {
		t.Fatalf("month %+v", month)
	}
	long := priceHistoryQuery("tok", 0, 90*24*3600)
	if long.Get("interval") != "max" || long.Get("bucket_seconds") != "10800" {
		t.Fatalf("long %+v", long)
	}
}
