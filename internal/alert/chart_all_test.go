package alert

import (
	"bytes"
	"context"
	"image/png"
	"testing"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestChartGlyphAndLabels(t *testing.T) {
	if got := chartGlyphText("25 bps increase"); got != "25 BPS INCREASE" {
		t.Fatalf("glyph %q", got)
	}
	if got := formatChartCents(0.185); got != "18.5¢" {
		t.Fatalf("cents %q", got)
	}
	if got := formatChartCents(0.02); got != "2.0¢" {
		t.Fatalf("floor cents %q", got)
	}
	placed := placeLabels([]int{10, 12, 14, 80}, labelGap, 0, 200)
	for i := 1; i < len(placed); i++ {
		if placed[i]-placed[i-1] < labelGap && placed[i] != placed[i-1] {
			t.Fatalf("overlap %+v", placed)
		}
	}
	if placed[0] > placed[1] || placed[1] > placed[2] {
		t.Fatalf("order %+v", placed)
	}
}

func TestChartNeedsLowPanel(t *testing.T) {
	cheap := []paintedSeries{
		{ChartSeries: ChartSeries{Last: 0.40}},
		{ChartSeries: ChartSeries{Last: 0.03}},
		{ChartSeries: ChartSeries{Last: 0.05}},
	}
	if !chartNeedsLowPanel(cheap) {
		t.Fatal("expected a lower panel")
	}
	onlyLow := []paintedSeries{
		{ChartSeries: ChartSeries{Last: 0.04}},
		{ChartSeries: ChartSeries{Last: 0.07}},
	}
	if chartNeedsLowPanel(onlyLow) {
		t.Fatal("a chart that is already in cents does not need a second panel")
	}
}

func TestRenderMultiLowPanel(t *testing.T) {
	start := time.Now().Add(-time.Hour).Unix()
	rep := ChartReport{
		Title:  "Fed decision",
		Window: time.Hour,
		Series: []ChartSeries{
			{Name: "25 bps increase", Last: 0.62, Points: []polymarket.PricePoint{{Time: start, Price: 0.55}, {Time: start + 1800, Price: 0.62}}},
			{Name: "No change", Last: 0.21, Points: []polymarket.PricePoint{{Time: start, Price: 0.25}, {Time: start + 1800, Price: 0.21}}},
			{Name: "50 bps increase", Last: 0.031, Points: []polymarket.PricePoint{{Time: start, Price: 0.04}, {Time: start + 1800, Price: 0.031}}},
			{Name: "25 bps decrease", Last: 0.048, Points: []polymarket.PricePoint{{Time: start, Price: 0.02}, {Time: start + 1800, Price: 0.048}}},
		},
	}
	pngBytes, err := RenderMulti(rep, start, start+3600)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != chartAllW || cfg.Height != chartH+lowPanelH {
		t.Fatalf("size %dx%d", cfg.Width, cfg.Height)
	}
}

type fakeChartAllAPI struct {
	fakeChartAPI
	markets []polymarket.EventMarket
	byToken map[string]polymarket.PriceHistory
}

func (f fakeChartAllAPI) FetchEventMarkets(context.Context, string) ([]polymarket.EventMarket, error) {
	return f.markets, nil
}

func (f fakeChartAllAPI) FetchTokenPriceHistory(_ context.Context, tokenID string, _, _ int64) (polymarket.PriceHistory, error) {
	h, ok := f.byToken[tokenID]
	if !ok {
		return polymarket.PriceHistory{TokenID: tokenID}, nil
	}
	h.TokenID = tokenID
	return h, nil
}

func TestFetchChartAll(t *testing.T) {
	now := time.Now().Unix()
	pts := func(price float64) []polymarket.PricePoint {
		return []polymarket.PricePoint{{Time: now - 3600, Price: price}, {Time: now - 60, Price: price}}
	}
	api := fakeChartAllAPI{
		fakeChartAPI: fakeChartAPI{hit: polymarket.SearchMarket{
			Market: polymarket.Market{
				ConditionID: "0xhi",
				Question:    "Will rates rise 25 bps?",
				Slug:        "up-25",
				EventSlug:   "fed-decision",
				URL:         "https://polymarket.com/event/fed-decision/up-25",
			},
			EventTitle: "Fed decision",
			Active:     true,
		}},
		markets: []polymarket.EventMarket{
			{SearchMarket: polymarket.SearchMarket{
				Market:         polymarket.Market{ConditionID: "0xhi", Question: "Will rates rise 25 bps?", Slug: "up-25", EventSlug: "fed-decision", TokenIDs: []string{"hi"}, Outcomes: []string{"Yes", "No"}},
				GroupItemTitle: "25 bps increase",
				EventTitle:     "Fed decision",
			}, YesPrice: 0.62},
			{SearchMarket: polymarket.SearchMarket{
				Market:         polymarket.Market{ConditionID: "0xlo", Question: "Will rates rise 50 bps?", Slug: "up-50", EventSlug: "fed-decision", TokenIDs: []string{"lo"}, Outcomes: []string{"Yes", "No"}},
				GroupItemTitle: "50 bps increase",
				EventTitle:     "Fed decision",
			}, YesPrice: 0.04},
			{SearchMarket: polymarket.SearchMarket{
				Market:         polymarket.Market{ConditionID: "0xmid", Question: "No change?", Slug: "flat", EventSlug: "fed-decision", TokenIDs: []string{"mid"}, Outcomes: []string{"Yes", "No"}},
				GroupItemTitle: "No change",
				EventTitle:     "Fed decision",
			}, YesPrice: 0.22},
			{SearchMarket: polymarket.SearchMarket{
				Market:         polymarket.Market{ConditionID: "0xdust", Question: "50 bps cut?", Slug: "cut", EventSlug: "fed-decision", TokenIDs: []string{"dust"}, Outcomes: []string{"Yes", "No"}},
				GroupItemTitle: "50 bps decrease",
				EventTitle:     "Fed decision",
			}, YesPrice: 0.006},
		},
		byToken: map[string]polymarket.PriceHistory{
			"hi":   {Points: pts(0.62)},
			"lo":   {Points: pts(0.04)},
			"mid":  {Points: pts(0.22)},
			"dust": {Points: pts(0.006)},
		},
	}
	rep, err := FetchChartAll(context.Background(), api, "https://polymarket.com/event/fed-decision/up-25", time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Title != "Fed decision" || rep.URL != "https://polymarket.com/event/fed-decision" {
		t.Fatalf("title %q url %q", rep.Title, rep.URL)
	}
	if len(rep.Series) != 3 || len(rep.PNG) < 8 {
		t.Fatalf("series %d png %d", len(rep.Series), len(rep.PNG))
	}
	for _, s := range rep.Series {
		if s.Name == "50 bps decrease" || s.Last < chartMinPrice {
			t.Fatalf("kept dust %+v", s)
		}
	}

	api.markets[0].YesPrice = 0.005
	api.markets[1].YesPrice = 0.004
	api.markets[2].YesPrice = 0.003
	api.byToken = nil
	_, err = FetchChartAll(context.Background(), api, "https://polymarket.com/event/fed-decision/up-25", time.Hour, nil)
	if err != ErrChartFloor {
		t.Fatalf("floor err %v", err)
	}
}
