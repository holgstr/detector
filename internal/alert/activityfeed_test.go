package alert

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestBuildActivityFeedLiveIsNewest(t *testing.T) {
	trades := make([]polymarket.Trade, 0, maxActivityShow+1)
	for i := 0; i < maxActivityShow+1; i++ {
		trades = append(trades, polymarket.Trade{
			ProxyWallet: "0xabc123def456",
			Name:        "ada",
			Side:        "BUY",
			Outcome:     "Yes",
			Title:       "Election",
			Price:       0.4,
			Size:        1000,
			Timestamp:   int64(i + 1),
		})
	}
	// Oldest row is the biggest. The live page must keep the newest, not it.
	trades[0].Size = 1_000_000
	now := time.Unix(10_000, 0)
	r := BuildActivityFeed(trades, 0, 0, 100, false, now)
	if !r.Capped || r.Largest || r.Total != maxActivityShow+1 || len(r.Fills) != maxActivityShow {
		t.Fatalf("%+v fills=%d", r, len(r.Fills))
	}
	if r.Fills[0].Timestamp != int64(maxActivityShow+1) {
		t.Fatalf("newest first: %+v", r.Fills[0])
	}
	if r.Fills[0].Verb != "bought" || r.Fills[0].Name != "ada" {
		t.Fatalf("%+v", r.Fills[0])
	}
	text := strings.Join(FormatActivityFeed(r), "\n")
	if !strings.Contains(text, "Activity · min $100") || !strings.Contains(text, "Showing the 25 most recent") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "ada bought Yes at 40c ($400)") || !strings.Contains(text, "Election ·") {
		t.Fatal(text)
	}
}

func TestBuildActivityFeedWindowKeepsLargest(t *testing.T) {
	trades := []polymarket.Trade{
		{Name: "small", Side: "BUY", Outcome: "No", Title: "Tiny", Price: 0.5, Size: 200, Timestamp: 500},
		{Name: "huge", Side: "SELL", Outcome: "Aurora", Title: "Dota", Price: 0.6, Size: 10_000, Timestamp: 100},
	}
	for i := 0; i < maxActivityShow; i++ {
		trades = append(trades, polymarket.Trade{
			Name: "mid", Side: "BUY", Outcome: "Yes", Title: "Mid",
			Price: 0.5, Size: 400, Timestamp: int64(200 + i),
		})
	}
	now := time.Unix(1_000, 0)
	r := BuildActivityFeed(trades, time.Hour, 1, 100, false, now)
	if !r.Largest || r.Total != maxActivityShow+2 || len(r.Fills) != maxActivityShow {
		t.Fatalf("total=%d fills=%d largest=%v", r.Total, len(r.Fills), r.Largest)
	}
	foundHuge := false
	foundSmall := false
	for _, f := range r.Fills {
		if f.Name == "huge" {
			foundHuge = true
			if f.Verb != "sold" || f.Outcome != "Aurora" {
				t.Fatalf("%+v", f)
			}
		}
		if f.Name == "small" {
			foundSmall = true
		}
	}
	if !foundHuge || foundSmall {
		t.Fatalf("huge=%v small=%v", foundHuge, foundSmall)
	}
	if r.Fills[0].Timestamp < r.Fills[len(r.Fills)-1].Timestamp {
		t.Fatal("largest set should still read newest first")
	}
	text := strings.Join(FormatActivityFeed(r), "\n")
	if !strings.Contains(text, "Largest 25 of 27 · last 1h · min $100") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "huge sold Aurora at 60c ($6.0k)") {
		t.Fatal(text)
	}
}

func TestBuildActivityFeedDropsBelowMinAndBeforeWindow(t *testing.T) {
	trades := []polymarket.Trade{
		{Name: "old", Side: "BUY", Outcome: "Yes", Title: "Old", Price: 0.5, Size: 10_000, Timestamp: 10},
		{Name: "dust", Side: "BUY", Outcome: "Yes", Title: "Dust", Price: 0.5, Size: 10, Timestamp: 200},
		{Pseudonym: "Quick-Slippers", Name: "0xf483653F527A9EE5730EAF28709C2856Ab5Fa89c-1765271749237", Side: "BUY", Outcome: "No", Title: "Kept", Price: 0.51, Size: 400, Timestamp: 300, ProxyWallet: "0x1111111111111111"},
	}
	now := time.Unix(400, 0)
	r := BuildActivityFeed(trades, time.Hour, 100, 100, true, now)
	if r.Total != 1 || len(r.Fills) != 1 || r.Fills[0].Name != "Quick-Slippers" || !r.Truncated {
		t.Fatalf("%+v", r)
	}
	text := strings.Join(FormatActivityFeed(r), "\n")
	if !strings.Contains(text, "Tape truncated") || !strings.Contains(text, "Quick-Slippers bought No") {
		t.Fatal(text)
	}
}

func TestFormatActivityFeedEmpty(t *testing.T) {
	text := strings.Join(FormatActivityFeed(ActivityFeedReport{Window: 15 * time.Minute, MinUSD: 100}), "\n")
	if !strings.Contains(text, "No fills in the last 15m at $100+.") {
		t.Fatal(text)
	}
	if _, n := MarketFromReply(text); n != 0 {
		t.Fatalf("global empty n=%d\n%s", n, text)
	}
}

func TestFormatActivityFeedOneMarket(t *testing.T) {
	now := time.Unix(1_000, 0)
	text := strings.Join(FormatActivityFeed(ActivityFeedReport{
		Window:      time.Hour,
		MinUSD:      100,
		Now:         now,
		MarketTitle: "Fed decision in September?",
		Fills: []ActivityFill{
			{Name: "ada", Verb: "bought", Outcome: "Yes", Title: "Fed decision in September?", Price: 0.4, USD: 400, Timestamp: 900},
			{Name: "bob", Verb: "sold", Outcome: "No", Title: "Fed decision in September?", Price: 0.6, USD: 600, Timestamp: 800},
		},
	}), "\n")
	got, n := MarketFromReply(text)
	if n != 1 || got != "Fed decision in September?" {
		t.Fatalf("n=%d %q\n%s", n, got, text)
	}
	if strings.Contains(text, "Activity") || !strings.Contains(text, "Fed decision in September?\n(") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "ada bought Yes at 40c ($400) ·") || strings.Count(text, "Fed decision") != 1 {
		t.Fatal(text)
	}
}

func TestFormatActivityFeedEmptyMarket(t *testing.T) {
	text := strings.Join(FormatActivityFeed(ActivityFeedReport{MarketTitle: "Fed decision?", MinUSD: 100}), "\n")
	got, n := MarketFromReply(text)
	if n != 1 || got != "Fed decision?" {
		t.Fatalf("n=%d %q\n%s", n, got, text)
	}
}

func TestFetchActivityFeedUsesReplyMarket(t *testing.T) {
	now := time.Now().Unix()
	api := &fakeActivityAPI{
		hit: polymarket.SearchMarket{Market: polymarket.Market{
			ConditionID: "0xabc",
			Question:    "Fed decision in September?",
			Slug:        "fed",
		}},
		trades: []polymarket.Trade{
			{ConditionID: "0xabc", Name: "ada", Side: "BUY", Outcome: "Yes", Title: "Fed decision in September?", Price: 0.4, Size: 1000, Timestamp: now},
			{ConditionID: "0xother", Name: "bob", Side: "BUY", Outcome: "No", Title: "Other", Price: 0.5, Size: 1000, Timestamp: now - 10},
		},
	}
	rep, err := FetchActivityFeed(context.Background(), api, time.Hour, 100, "https://polymarket.com/event/ev/fed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if api.got.Condition != "0xabc" || api.got.Since <= 0 || api.got.MinCash != 100 {
		t.Fatalf("opt %+v", api.got)
	}
	if rep.MarketTitle != "Fed decision in September?" || len(rep.Fills) != 1 || rep.Fills[0].Name != "ada" {
		t.Fatalf("%+v", rep)
	}
	bare, err := FetchActivityFeed(context.Background(), api, 0, 100, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if api.got.Condition != "" || api.got.Since != 0 || bare.MarketTitle != "" || len(bare.Fills) != 2 {
		t.Fatalf("bare title=%q fills=%d opt %+v", bare.MarketTitle, len(bare.Fills), api.got)
	}
}

type fakeActivityAPI struct {
	hit    polymarket.SearchMarket
	trades []polymarket.Trade
	got    polymarket.FetchTradeFeedOptions
}

func (f *fakeActivityAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return f.hit, nil
}
func (f *fakeActivityAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return []polymarket.SearchMarket{f.hit}, nil
}
func (f *fakeActivityAPI) FetchPositions(context.Context, polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	return nil, nil
}
func (f *fakeActivityAPI) FetchTradeFeed(_ context.Context, opt polymarket.FetchTradeFeedOptions) ([]polymarket.Trade, bool, error) {
	f.got = opt
	return f.trades, false, nil
}
