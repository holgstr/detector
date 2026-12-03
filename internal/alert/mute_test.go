package alert

import (
	"context"
	"strings"
	"testing"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestMuteEventCoversEveryOption(t *testing.T) {
	ev := muteFromMarket(
		polymarket.SearchMarket{
			Market:     polymarket.Market{ConditionID: "0xAAA", Slug: "merz", Question: "Will Merz win?", EventSlug: "next-chancellor"},
			EventTitle: "Next German Chancellor",
		},
		polymarket.EventListing{
			Slug:  "next-chancellor",
			Title: "Next German Chancellor",
			Markets: []polymarket.Market{
				{ConditionID: "0xaaa", Slug: "merz"},
				{ConditionID: "0xbbb", Slug: "scholz"},
			},
		},
	)
	s := &State{}
	if s.MuteEvent(ev) {
		t.Fatal("first mute should be new")
	}
	if !s.MuteEvent(ev) {
		t.Fatal("repeat should be already muted")
	}
	if len(s.Muted) != 1 {
		t.Fatalf("dup %+v", s.Muted)
	}
	if !s.MutedActivity("next-chancellor", "0xnew", "new-option") {
		t.Fatal("later option on the event should stay muted")
	}
	if !s.MutedActivity("", "0xBBB", "") {
		t.Fatal("sibling condition id")
	}
	if s.MutedActivity("fed-decision", "0xfed", "cut") {
		t.Fatal("other event")
	}
	if FormatMuted(ev, false) != "Muted Next German Chancellor.\nBuy and sell alerts stay off for every option." {
		t.Fatal(FormatMuted(ev, false))
	}
	if FormatMuted(ev, true) != "Already muted Next German Chancellor." {
		t.Fatal(FormatMuted(ev, true))
	}
}

func TestUnmuteQuery(t *testing.T) {
	s := &State{Muted: []MutedEvent{
		{Title: "Next German Chancellor", EventSlug: "next-chancellor", Slugs: []string{"merz"}},
		{Title: "Fed decision in September", EventSlug: "fed-decision"},
	}}
	if _, hits := s.UnmuteQuery(""); hits != 2 || len(s.Muted) != 2 {
		t.Fatalf("bare unmute with two should ask: hits=%d", hits)
	}
	got, hits := s.UnmuteQuery("chancellor")
	if hits != 1 || got.EventSlug != "next-chancellor" || len(s.Muted) != 1 {
		t.Fatalf("got %+v hits=%d left=%d", got, hits, len(s.Muted))
	}
	if FormatUnmuted(got) != "Unmuted Next German Chancellor." {
		t.Fatal(FormatUnmuted(got))
	}
	if _, hits = s.UnmuteQuery("nope"); hits != 0 {
		t.Fatalf("miss %d", hits)
	}
	got, hits = s.UnmuteQuery("")
	if hits != 1 || got.EventSlug != "fed-decision" || s.Muted != nil {
		t.Fatalf("only one: %+v %d %+v", got, hits, s.Muted)
	}
	if FormatMuteList(nil) != "No muted events." {
		t.Fatal(FormatMuteList(nil))
	}
}

func TestBuildPlanDropsMutedEvent(t *testing.T) {
	w := "0xc8b9a30184244d427169cf62485dde6041b2b836"
	s := &State{Seeded: true, Seen: map[string]int64{}}
	s.MuteEvent(MutedEvent{Title: "Next German Chancellor", EventSlug: "next-chancellor", ConditionIDs: []string{"0xaaa"}})
	merz := act(w, "merz", "BUY", "Yes", 400, 0.4, 20, "merz")
	merz.EventSlug = "next-chancellor"
	merz.ConditionID = "0xaaa"
	scholz := act(w, "scholz", "SELL", "Yes", 300, 0.2, 21, "scholz")
	scholz.EventSlug = "next-chancellor"
	scholz.ConditionID = "0xbbb"
	keep := act(w, "election", "BUY", "Yes", 200, 0.4, 22, "keep")
	p, err := BuildPlanAt(context.Background(), fakeSports{}, s, []polymarket.Activity{merz, scholz, keep}, 10, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Alerts) != 1 || p.Alerts[0].Slug != "election" {
		t.Fatalf("alerts %+v", p.Alerts)
	}
	if len(p.DropKeys) != 2 {
		t.Fatalf("drop %v", p.DropKeys)
	}
	s.CommitDropped(p)
	if !s.known(polymarket.ActivityKey(merz)) || !s.known(polymarket.ActivityKey(scholz)) {
		t.Fatal("muted fills should be marked seen")
	}
}

type fakeMuteAPI struct {
	hits    []polymarket.SearchMarket
	listing polymarket.EventListing
	listed  string
}

func (f *fakeMuteAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return polymarket.SearchMarket{}, nil
}

func (f *fakeMuteAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return f.hits, nil
}

func (f *fakeMuteAPI) FetchPositions(context.Context, polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	return nil, nil
}

func (f *fakeMuteAPI) FetchEventListing(_ context.Context, slug string) (polymarket.EventListing, error) {
	f.listed = slug
	return f.listing, nil
}

func TestResolveMuteUsesEventListing(t *testing.T) {
	api := &fakeMuteAPI{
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
	got, errMsg := ResolveMute(context.Background(), api, "Merz", nil)
	if errMsg != "" {
		t.Fatal(errMsg)
	}
	if api.listed != "next-chancellor" || got.Title != "Next German Chancellor" {
		t.Fatalf("listed %q %+v", api.listed, got)
	}
	if !muteCovers(got, "next-chancellor", "0xnew", "") || !muteCovers(got, "", "0xbbb", "") {
		t.Fatalf("cover %+v", got)
	}
	s := &State{}
	s.MuteEvent(MutedEvent{Title: "Other", EventSlug: "other", ConditionIDs: []string{"0xaaa"}})
	removed, ok := s.UnmuteEvent(got)
	if !ok || removed.Title != "Other" || s.Muted != nil {
		t.Fatalf("shared option should unmute: %+v %v %+v", removed, ok, s.Muted)
	}
	if _, errMsg = ResolveMute(context.Background(), api, "  ", nil); errMsg == "" || !strings.Contains(errMsg, "/mute") {
		t.Fatalf("usage %q", errMsg)
	}
}
