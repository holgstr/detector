package alert

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestFormatCompactVolume(t *testing.T) {
	cases := []struct {
		n    float64
		want string
	}{
		{0, "0"},
		{3.2, "3.2"},
		{9, "9"},
		{12, "12"},
		{842, "842"},
		{999, "999"},
		{12400, "12.4k"},
		{12000, "12k"},
		{1500, "1.5k"},
		{3.4e6, "3.4m"},
		{3e6, "3m"},
		{1.2e9, "1.2b"},
		{2e9, "2b"},
		{-3400000, "-3.4m"},
	}
	for _, tc := range cases {
		if got := FormatCompactVolume(tc.n); got != tc.want {
			t.Errorf("%v → %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestFormatVolumeReport(t *testing.T) {
	text := FormatVolumeReport(VolumeReport{
		Title:  "Will it happen?",
		Window: 24 * time.Hour,
		USD:    12400,
	})
	if text != "Will it happen?\n24h volume 12.4k" {
		t.Fatalf("%q", text)
	}
	got, n := MarketFromReply(text)
	if n != 1 || got != "Will it happen?" {
		t.Fatalf("reply n=%d %q", n, got)
	}
	text = FormatVolumeReport(VolumeReport{Title: "Aliens?", Lifetime: true, USD: 3.4e6})
	if text != "Aliens?\nall-time volume 3.4m" {
		t.Fatalf("%q", text)
	}
	got, n = MarketFromReply(text)
	if n != 1 || got != "Aliens?" {
		t.Fatalf("lifetime reply n=%d %q", n, got)
	}
	text = FormatVolumeReport(VolumeReport{
		Title:     "Busy",
		Window:    6 * time.Hour,
		USD:       100,
		Truncated: true,
		Capped:    true,
	})
	if !strings.Contains(text, "6h volume 100") || !strings.Contains(text, "Feed truncated") || !strings.Contains(text, "90d") {
		t.Fatalf("%q", text)
	}
}

func TestFetchVolumeReportPublished(t *testing.T) {
	api := &fakeVolumeAPI{
		hit: polymarket.SearchMarket{Market: polymarket.Market{
			ConditionID: "0xabc",
			Question:    "Will it happen?",
			Slug:        "will-it",
			URL:         "https://polymarket.com/event/ev/will-it",
		}},
		stats: polymarket.MarketVolume{Day: 12400, Week: 8e5, Month: 3.4e6, Year: 1.2e9, All: 2e9},
	}
	rep, err := FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 24*time.Hour, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.USD != 12400 || rep.Title != "Will it happen?" || api.trades != 0 || api.statsN != 1 {
		t.Fatalf("%+v calls stats=%d trades=%d", rep, api.statsN, api.trades)
	}
	rep, err = FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 7*24*time.Hour, false, nil)
	if err != nil || rep.USD != 8e5 {
		t.Fatalf("week %+v %v", rep, err)
	}
	rep, err = FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 30*24*time.Hour, false, nil)
	if err != nil || rep.USD != 3.4e6 {
		t.Fatalf("month %+v %v", rep, err)
	}
	rep, err = FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 365*24*time.Hour, false, nil)
	if err != nil || rep.USD != 1.2e9 {
		t.Fatalf("year %+v %v", rep, err)
	}
	rep, err = FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 0, true, nil)
	if err != nil || rep.USD != 2e9 || !rep.Lifetime {
		t.Fatalf("all %+v %v", rep, err)
	}
	if api.trades != 0 {
		t.Fatalf("published windows fetched trades %d", api.trades)
	}
}

func TestFetchVolumeReportSumsFills(t *testing.T) {
	api := &fakeVolumeAPI{
		hit: polymarket.SearchMarket{Market: polymarket.Market{
			ConditionID: "0xabc",
			Question:    "Will it happen?",
		}},
		fills: []polymarket.Trade{
			{Size: 100, Price: 0.5},
			{Size: 200, Price: 0.4},
			{Size: 10, Price: 0},
		},
		truncated: true,
	}
	rep, err := FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 6*time.Hour, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.USD != 130 || !rep.Truncated || rep.Window != 6*time.Hour || api.statsN != 0 || api.trades != 1 {
		t.Fatalf("%+v stats=%d trades=%d", rep, api.statsN, api.trades)
	}
	if api.gotStart <= 0 || api.gotEnd-api.gotStart != int64((6*time.Hour)/time.Second) {
		t.Fatalf("window start=%d end=%d", api.gotStart, api.gotEnd)
	}
	rep, err = FetchVolumeReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", 200*24*time.Hour, false, nil)
	if err != nil || !rep.Capped || rep.Window != 90*24*time.Hour {
		t.Fatalf("cap %+v %v", rep, err)
	}
}

type fakeVolumeAPI struct {
	hit       polymarket.SearchMarket
	stats     polymarket.MarketVolume
	fills     []polymarket.Trade
	truncated bool
	statsN    int
	trades    int
	gotStart  int64
	gotEnd    int64
}

func (f *fakeVolumeAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return f.hit, nil
}
func (f *fakeVolumeAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return []polymarket.SearchMarket{f.hit}, nil
}
func (f *fakeVolumeAPI) FetchPositions(context.Context, polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	return nil, nil
}
func (f *fakeVolumeAPI) FetchMarketVolume(context.Context, string) (polymarket.MarketVolume, error) {
	f.statsN++
	return f.stats, nil
}
func (f *fakeVolumeAPI) FetchTakerTrades(_ context.Context, _ string, start, end int64) ([]polymarket.Trade, bool, error) {
	f.trades++
	f.gotStart = start
	f.gotEnd = end
	return f.fills, f.truncated, nil
}
