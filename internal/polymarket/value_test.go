package polymarket

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchValue(t *testing.T) {
	const addr = "0x448861155279dbf833d041b963e3ac854599e319"
	var gotPath, gotUser string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUser = r.URL.Query().Get("user")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"proxy_wallet": addr,
				"value":        1250.4375,
			},
		})
	}))
	t.Cleanup(ts.Close)

	c := NewClient()
	c.HTTP = ts.Client()
	c.HTTP.Transport = rewriteHost(ts.URL)
	c.DataBase = ts.URL

	usd, err := c.FetchValue(context.Background(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v2/value" || gotUser != addr {
		t.Fatalf("path=%s user=%s", gotPath, gotUser)
	}
	if math.Abs(usd-1250.4375) > 1e-9 {
		t.Fatalf("usd %v", usd)
	}
}

func TestFetchValueZero(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"proxy_wallet": "0x448861155279dbf833d041b963e3ac854599e319",
				"value":        0,
			},
		})
	}))
	t.Cleanup(ts.Close)

	c := NewClient()
	c.HTTP = ts.Client()
	c.HTTP.Transport = rewriteHost(ts.URL)
	c.DataBase = ts.URL

	usd, err := c.FetchValue(context.Background(), "0x448861155279dbf833d041b963e3ac854599e319")
	if err != nil {
		t.Fatal(err)
	}
	if usd != 0 {
		t.Fatalf("usd %v", usd)
	}
}

func TestFetchValueRejectsName(t *testing.T) {
	c := NewClient()
	if _, err := c.FetchValue(context.Background(), "Flipadelphia"); err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchValueMissingData(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": nil})
	}))
	t.Cleanup(ts.Close)

	c := NewClient()
	c.HTTP = ts.Client()
	c.HTTP.Transport = rewriteHost(ts.URL)
	c.DataBase = ts.URL

	if _, err := c.FetchValue(context.Background(), "0x448861155279dbf833d041b963e3ac854599e319"); err == nil {
		t.Fatal("expected error")
	}
}
