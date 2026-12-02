package polymarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchUserPnL(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/user-pnl" {
			t.Errorf("path=%s", r.URL.Path)
		}
		got = r.URL.RawQuery
		pos := 12.5
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"proxy_wallet":    "0xabc",
				"interval":        "12h",
				"fidelity":        "1h",
				"source_fidelity": "1h",
				"points": []map[string]any{
					{"timestamp": 10, "position_pnl": nil, "realized_pnl": 1.0},
					{"timestamp": 20, "position_pnl": pos, "realized_pnl": 4.0},
				},
			},
		})
	}))
	t.Cleanup(ts.Close)

	c := NewClient()
	c.HTTP = ts.Client()
	c.HTTP.Transport = rewriteHost(ts.URL)
	c.DataBase = ts.URL

	series, err := c.FetchUserPnL(context.Background(), "0xabc", "12h", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "user=0xabc") || !strings.Contains(got, "interval=12h") || !strings.Contains(got, "fidelity=1h") {
		t.Fatalf("query=%s", got)
	}
	if series.Interval != "12h" || len(series.Points) != 2 {
		t.Fatalf("%+v", series)
	}
	if series.Points[0].PositionPnL != nil || series.Points[0].RealizedPnL == nil || *series.Points[0].RealizedPnL != 1 {
		t.Fatalf("point0 %+v", series.Points[0])
	}
	if series.Points[1].PositionPnL == nil || *series.Points[1].PositionPnL != 12.5 {
		t.Fatalf("point1 %+v", series.Points[1])
	}
}

func TestFetchPositionsPnLAndStatus(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{
				"proxy_wallet":   "0xaaa",
				"condition_id":   "0xabc",
				"outcome":        "Yes",
				"current_size":   10,
				"realized_pnl":   2.5,
				"unrealized_pnl": -0.5,
				"total_pnl":      2,
			}},
			"pagination": map[string]any{"has_more": false},
		})
	}))
	t.Cleanup(ts.Close)

	c := NewClient()
	c.HTTP = ts.Client()
	c.HTTP.Transport = rewriteHost(ts.URL)
	c.DataBase = ts.URL

	pos, err := c.FetchPositions(context.Background(), FetchPositionsOptions{
		User:   "0xaaa",
		Market: "0xabc",
		Status: "CLOSED",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "status=CLOSED") {
		t.Fatalf("query=%s", got)
	}
	if len(pos) != 1 || pos[0].LegPnL() != 2 {
		t.Fatalf("%+v", pos)
	}
}

func TestLegPnLFallsBackToTotal(t *testing.T) {
	if (Position{TotalPnL: 4}).LegPnL() != 4 {
		t.Fatal("total")
	}
	if (Position{RealizedPnL: 1, UnrealizedPnL: 2, TotalPnL: 9}).LegPnL() != 3 {
		t.Fatal("components")
	}
}
