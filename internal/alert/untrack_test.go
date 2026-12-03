package alert

import (
	"context"
	"strings"
	"testing"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestRemoveEventTrackingDropsEveryOption(t *testing.T) {
	target := untrackTarget(
		polymarket.SearchMarket{
			Market:     polymarket.Market{ConditionID: "0xaaa", Slug: "merz", Question: "Will Merz win?", EventSlug: "next-chancellor"},
			EventTitle: "Next German Chancellor",
		},
		polymarket.EventListing{
			Slug:  "next-chancellor",
			Title: "Next German Chancellor",
			Markets: []polymarket.Market{
				{ConditionID: "0xaaa", Slug: "merz", Question: "Will Merz win?", EventSlug: "next-chancellor"},
				{ConditionID: "0xbbb", Slug: "scholz", Question: "Will Scholz win?", EventSlug: "next-chancellor"},
				{ConditionID: "0xOLD", Slug: "old", EventSlug: "next-chancellor"},
			},
		},
	)
	if target.Title != "Next German Chancellor" {
		t.Fatalf("title %q", target.Title)
	}
	s := &State{
		PriceAlerts: []PriceAlert{
			{Title: "Will Merz win?", ConditionID: "0xAAA", Slug: "merz"},
			{Title: "Will Scholz win?", ConditionID: "0xbbb"},
			{Title: "Rain", ConditionID: "0xrain", Slug: "rain"},
		},
		PriceWatches: []PriceWatch{
			{Title: "Will Merz win?", ConditionID: "0xaaa", Outcome: "Yes"},
			{Title: "Will Merz win?", ConditionID: "0xaaa", Outcome: "No"},
			{Title: "Will Scholz win?", ConditionID: "0xbbb", Outcome: "Yes"},
			{Title: "Old candidate", Slug: "old", Outcome: "No"},
			{Title: "Sibling via URL", URL: "https://polymarket.com/event/next-chancellor/other", Outcome: "Yes"},
			{Title: "Other event", ConditionID: "0xother", URL: "https://polymarket.com/event/fed-decision/cut", Outcome: "No"},
		},
	}
	got := s.RemoveEventTracking(target)
	if got.Alerts != 2 || got.Watches != 5 {
		t.Fatalf("removed %+v", got)
	}
	if len(s.PriceAlerts) != 1 || s.PriceAlerts[0].Title != "Rain" {
		t.Fatalf("alerts %+v", s.PriceAlerts)
	}
	if len(s.PriceWatches) != 1 || s.PriceWatches[0].Title != "Other event" {
		t.Fatalf("watches %+v", s.PriceWatches)
	}
	text := FormatUntrack(target.Title, got, len(s.PriceAlerts), len(s.PriceWatches))
	if text != "Stopped 5 price watches and 2 price alerts on Next German Chancellor. 1 watch and 1 alert left." {
		t.Fatalf("text %q", text)
	}
}

func TestRemoveEventTrackingNothingThere(t *testing.T) {
	target := untrackTarget(polymarket.SearchMarket{
		Market: polymarket.Market{ConditionID: "0xaaa", Question: "Will it rain?", EventSlug: "weather"},
	}, polymarket.EventListing{})
	s := &State{PriceWatches: []PriceWatch{{Title: "Other", ConditionID: "0xother"}}}
	got := s.RemoveEventTracking(target)
	if got.Alerts != 0 || got.Watches != 0 || len(s.PriceWatches) != 1 {
		t.Fatalf("%+v watches=%d", got, len(s.PriceWatches))
	}
	if FormatUntrack(target.Title, got, 0, 1) != "Nothing tracked on Will it rain?." {
		t.Fatal(FormatUntrack(target.Title, got, 0, 1))
	}
}

func TestRemoveEventTrackingURLWhenListingFails(t *testing.T) {
	target := untrackTarget(polymarket.SearchMarket{
		Market: polymarket.Market{
			ConditionID: "0xaaa",
			Slug:        "merz",
			EventSlug:   "next-chancellor",
			URL:         "https://polymarket.com/event/next-chancellor/merz",
		},
		EventTitle: "Next German Chancellor",
	}, polymarket.EventListing{})
	s := &State{PriceWatches: []PriceWatch{
		{Title: "Merz", ConditionID: "0xaaa", Outcome: "Yes"},
		{Title: "Scholz", URL: "https://polymarket.com/event/next-chancellor/scholz", Outcome: "No"},
	}}
	got := s.RemoveEventTracking(target)
	if got.Watches != 2 || s.PriceWatches != nil {
		t.Fatalf("%+v %+v", got, s.PriceWatches)
	}
	if FormatUntrack(target.Title, got, 0, 0) != "Stopped 2 price watches on Next German Chancellor." {
		t.Fatal(FormatUntrack(target.Title, got, 0, 0))
	}
}

type fakeUntrackAPI struct {
	hits    []polymarket.SearchMarket
	listing polymarket.EventListing
	listErr error
	listed  string
}

func (f *fakeUntrackAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return polymarket.SearchMarket{}, nil
}

func (f *fakeUntrackAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return f.hits, nil
}

func (f *fakeUntrackAPI) FetchPositions(context.Context, polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	return nil, nil
}

func (f *fakeUntrackAPI) FetchEventListing(_ context.Context, slug string) (polymarket.EventListing, error) {
	f.listed = slug
	return f.listing, f.listErr
}

func TestResolveUntrackUsesEventListing(t *testing.T) {
	api := &fakeUntrackAPI{
		hits: []polymarket.SearchMarket{{
			Market:     polymarket.Market{ConditionID: "0xaaa", Slug: "merz", EventSlug: "next-chancellor", Question: "Will Merz win?"},
			EventTitle: "ignored when listing has a title",
			Active:     true,
		}},
		listing: polymarket.EventListing{
			Slug:  "next-chancellor",
			Title: "Next German Chancellor",
			Markets: []polymarket.Market{
				{ConditionID: "0xaaa", Slug: "merz"},
				{ConditionID: "0xbbb", Slug: "scholz"},
			},
		},
	}
	got, errMsg := ResolveUntrack(context.Background(), api, "Merz", nil)
	if errMsg != "" {
		t.Fatal(errMsg)
	}
	if api.listed != "next-chancellor" || got.Title != "Next German Chancellor" {
		t.Fatalf("listed %q title %q", api.listed, got.Title)
	}
	if !got.match.matches("0xbbb", "", "") || got.match.matches("0xother", "other", "") {
		t.Fatalf("match %+v", got.match)
	}
	if _, errMsg = ResolveUntrack(context.Background(), api, "  ", nil); errMsg == "" || !strings.Contains(errMsg, "/untrack") {
		t.Fatalf("usage %q", errMsg)
	}
}
