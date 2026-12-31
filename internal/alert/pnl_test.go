package alert

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

func f64(v float64) *float64 { return &v }

func TestAccountPnLDelta(t *testing.T) {
	start := int64(1_700_000_000)
	points := []polymarket.UserPnLPoint{
		{Timestamp: start, PositionPnL: f64(10)},
		{Timestamp: start + 6*3600, PositionPnL: f64(12)},
		{Timestamp: start + 12*3600, PositionPnL: f64(40)},
	}
	delta, from, to, partial, realized, ok := accountPnLDelta(points, 12*time.Hour, false)
	if !ok || partial || realized || delta != 30 || from != start || to != start+12*3600 {
		t.Fatalf("delta=%v from=%d to=%d partial=%v realized=%v ok=%v", delta, from, to, partial, realized, ok)
	}
	delta, _, _, partial, _, ok = accountPnLDelta(points[1:], 12*time.Hour, false)
	if !ok || !partial || delta != 28 {
		t.Fatalf("partial delta=%v partial=%v ok=%v", delta, partial, ok)
	}
	delta, _, _, partial, _, ok = accountPnLDelta(points, 0, true)
	if !ok || partial || delta != 40 {
		t.Fatalf("lifetime delta=%v partial=%v ok=%v", delta, partial, ok)
	}
	if _, _, _, _, _, ok = accountPnLDelta(points[:1], 12*time.Hour, false); ok {
		t.Fatal("one point should not invent a window")
	}
	realizedPts := []polymarket.UserPnLPoint{
		{Timestamp: start, RealizedPnL: f64(1)},
		{Timestamp: start + 3600, RealizedPnL: f64(4)},
	}
	delta, _, _, _, realized, ok = accountPnLDelta(realizedPts, time.Hour, false)
	if !ok || !realized || delta != 3 {
		t.Fatalf("realized delta=%v realized=%v ok=%v", delta, realized, ok)
	}
}

func TestFormatAccountPnL(t *testing.T) {
	got := FormatAccountPnL(AccountPnL{Name: "Flip", Window: 12 * time.Hour, PnL: 4200.5})
	if got != "Flip\n12h  $4,200.50" {
		t.Fatalf("%q", got)
	}
	got = FormatAccountPnL(AccountPnL{Name: "Flip", Lifetime: true, PnL: -12})
	if got != "Flip\nAll  -$12.00" {
		t.Fatalf("%q", got)
	}
	got = FormatAccountPnL(AccountPnL{
		Name: "Flip", Window: 12 * time.Hour, PnL: 3,
		From: 0, To: 5 * 3600, Partial: true,
	})
	if !strings.Contains(got, "12h (from 5h)") || !strings.Contains(got, "$3.00") {
		t.Fatalf("%q", got)
	}
}

func TestFormatMarketPnLAndReply(t *testing.T) {
	body := FormatMarketPnL(MarketPnL{Name: "Flip", Title: "Will it rain?", PnL: 10, HasPosition: true})
	if body != "Will it rain?\nFlip\nTotal  $10.00" {
		t.Fatalf("%q", body)
	}
	q, n := MarketFromReply(body)
	if n != 1 || q != "Will it rain?" {
		t.Fatalf("market from pnl %q n=%d", q, n)
	}
	name, ok := TraderFromReply(body)
	if !ok || name != "Flip" {
		t.Fatalf("trader %q ok=%v", name, ok)
	}
	empty := FormatMarketPnL(MarketPnL{Name: "Flip", Title: "Will it rain?"})
	if !strings.Contains(empty, "No position on that market.") {
		t.Fatalf("%q", empty)
	}
	name, ok = TraderFromReply(empty)
	if !ok || name != "Flip" {
		t.Fatalf("empty trader %q ok=%v", name, ok)
	}
}

func TestTraderFromReply(t *testing.T) {
	fill := Format(Alert{
		Name: "Snow Lover", Side: "BUY", Outcome: "No", Size: 32000, Price: 0.32,
		Title: "Fed decision in September?",
	})
	name, ok := TraderFromReply(fill)
	if !ok || name != "Snow Lover" {
		t.Fatalf("fill %q ok=%v\n%s", name, ok, fill)
	}
	name, ok = TraderFromReply(FormatCash("Flipadelphia", 12))
	if !ok || name != "Flipadelphia" {
		t.Fatalf("cash %q ok=%v", name, ok)
	}
	name, ok = TraderFromReply(FormatNetValue("Flipadelphia", 100, 12))
	if !ok || name != "Flipadelphia" {
		t.Fatalf("netvalue %q ok=%v", name, ok)
	}
	name, ok = TraderFromReply(FormatAccountPnL(AccountPnL{Name: "Flip", Window: 12 * time.Hour, PnL: 1}))
	if !ok || name != "Flip" {
		t.Fatalf("account %q ok=%v", name, ok)
	}
	port := FormatPortReport(PortReport{
		Name: "Flip",
		Holdings: []PortHolding{{
			Title: "Will it rain?", Outcome: "YES", Size: 10, MarketValue: 200,
		}},
	})
	name, ok = TraderFromReply(strings.Join(port, "\n\n"))
	if !ok || name != "Flip" {
		t.Fatalf("port %q ok=%v\n%s", name, ok, port)
	}
	two := "Flip\n+10 YES  Fed decision?\n\nBob\n-5 NO  Other market"
	if _, ok = TraderFromReply(two); ok {
		t.Fatal("two traders should not resolve")
	}
	if _, ok = TraderFromReply("Fed decision?\nYES @ 32c\nFlip 10k"); ok {
		t.Fatal("pos list is not one trader")
	}
}

type fakePnLAPI struct {
	open    []polymarket.Position
	closed  []polymarket.Position
	status  []string
	markets []string
	market  polymarket.Market
	listing polymarket.EventListing
	listErr error
	listed  string
}

func (f *fakePnLAPI) FetchPositions(_ context.Context, opt polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	f.status = append(f.status, opt.Status)
	f.markets = append(f.markets, opt.Market)
	if opt.Status == "CLOSED" {
		return f.closed, nil
	}
	return f.open, nil
}

func (f *fakePnLAPI) FetchEventListing(_ context.Context, eventSlug string) (polymarket.EventListing, error) {
	f.listed = eventSlug
	return f.listing, f.listErr
}

func (f *fakePnLAPI) ResolveMarket(context.Context, string) (polymarket.Market, error) {
	return f.market, nil
}

func (f *fakePnLAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return polymarket.SearchMarket{}, nil
}

func (f *fakePnLAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return nil, nil
}

func TestFetchMarketPnLSumsOpenAndClosed(t *testing.T) {
	cid := "0x" + strings.Repeat("ab", 32)
	api := &fakePnLAPI{
		market: polymarket.Market{ConditionID: cid, Question: "Will it rain?", Slug: "rain"},
		open: []polymarket.Position{{
			ConditionID: cid, RealizedPnL: 5, UnrealizedPnL: -1,
		}},
		closed: []polymarket.Position{{
			ConditionID: cid, TotalPnL: 7,
		}},
	}
	rep, err := FetchMarketPnL(context.Background(), api, sharps.Wallet{Name: "Flip", Address: "0x1"}, cid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasPosition || rep.PnL != 11 || rep.Title != "Will it rain?" {
		t.Fatalf("%+v", rep)
	}
	if strings.Join(api.status, ",") != "OPEN,CLOSED" {
		t.Fatalf("status %v", api.status)
	}
}

func TestFetchMarketPnLNetsEveryEventOption(t *testing.T) {
	party := "0x" + strings.Repeat("aa", 32)
	other := "0x" + strings.Repeat("bb", 32)
	old := "0x" + strings.Repeat("cc", 32)
	api := &fakePnLAPI{
		market: polymarket.Market{
			ConditionID: party, Question: "Will the Social Democrats win?",
			Slug: "sd", EventSlug: "swedish-election",
		},
		listing: polymarket.EventListing{
			Slug:  "swedish-election",
			Title: "Swedish election winner",
			Markets: []polymarket.Market{
				{ConditionID: party},
				{ConditionID: other},
				{ConditionID: old},
			},
		},
		open: []polymarket.Position{
			{ConditionID: party, RealizedPnL: 5, UnrealizedPnL: -1},
			{ConditionID: other, TotalPnL: 20},
			{ConditionID: "0x" + strings.Repeat("dd", 32), TotalPnL: 100},
		},
		closed: []polymarket.Position{
			{ConditionID: old, TotalPnL: -4},
		},
	}
	rep, err := FetchMarketPnL(context.Background(), api, sharps.Wallet{Name: "Flip", Address: "0x1"}, party, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasPosition || rep.PnL != 20 || rep.Title != "Swedish election winner" {
		t.Fatalf("%+v", rep)
	}
	if api.listed != "swedish-election" {
		t.Fatalf("listed %q", api.listed)
	}
	want := party + "," + other + "," + old
	if len(api.markets) != 2 || api.markets[0] != want || api.markets[1] != want {
		t.Fatalf("markets %v", api.markets)
	}
}

func TestFetchMarketPnLKeepsSingleMarketWhenListingFails(t *testing.T) {
	cid := "0x" + strings.Repeat("ab", 32)
	api := &fakePnLAPI{
		market:  polymarket.Market{ConditionID: cid, Question: "Will it rain?", EventSlug: "weather"},
		listErr: context.Canceled,
		open:    []polymarket.Position{{ConditionID: cid, TotalPnL: 3}},
	}
	rep, err := FetchMarketPnL(context.Background(), api, sharps.Wallet{Name: "Flip", Address: "0x1"}, cid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasPosition || rep.PnL != 3 || rep.Title != "Will it rain?" {
		t.Fatalf("%+v", rep)
	}
	if len(api.markets) != 2 || api.markets[0] != cid {
		t.Fatalf("markets %v", api.markets)
	}
}

type fakeUserPnL struct {
	interval string
	fidelity string
	series   polymarket.UserPnLSeries
}

func (f *fakeUserPnL) FetchUserPnL(_ context.Context, _, interval, fidelity string) (polymarket.UserPnLSeries, error) {
	f.interval = interval
	f.fidelity = fidelity
	return f.series, nil
}

func TestFetchAccountPnL(t *testing.T) {
	start := int64(1_700_000_000)
	api := &fakeUserPnL{series: polymarket.UserPnLSeries{Points: []polymarket.UserPnLPoint{
		{Timestamp: start, PositionPnL: f64(10)},
		{Timestamp: start + 12*3600, PositionPnL: f64(15)},
	}}}
	rep, err := FetchAccountPnL(context.Background(), api, sharps.Wallet{Name: "Flip", Address: "0x1"}, 12*time.Hour, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.PnL != 5 || api.interval != "12h" || api.fidelity != "1h" {
		t.Fatalf("%+v interval=%s fidelity=%s", rep, api.interval, api.fidelity)
	}
	if _, err = FetchAccountPnL(context.Background(), api, sharps.Wallet{Address: "0x1"}, 15*time.Minute, false); err == nil {
		t.Fatal("expected short window error")
	}
}
