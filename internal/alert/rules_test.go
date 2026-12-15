package alert

import (
	"context"
	"strings"
	"testing"

	"github.com/holgstr/detector/internal/polymarket"
)

func TestFormatRulesReport(t *testing.T) {
	text := FormatRulesReport(RulesReport{
		Title:  "Will it happen?",
		Text:   "This market resolves to \"Yes\" if it happens.\n\nOtherwise, it resolves to \"No\".",
		Source: "https://example.com/result",
	})
	if len(text) != 1 {
		t.Fatalf("chunks %d", len(text))
	}
	want := "Will it happen?\nRules\n\nThis market resolves to \"Yes\" if it happens.\n\nOtherwise, it resolves to \"No\".\n\nSource: https://example.com/result"
	if text[0] != want {
		t.Fatalf("%q", text[0])
	}
	got, n := MarketFromReply(text[0])
	if n != 1 || got != "Will it happen?" {
		t.Fatalf("reply n=%d %q", n, got)
	}
}

func TestFormatRulesReportSkipsRepeatedSource(t *testing.T) {
	text := FormatRulesReport(RulesReport{
		Title:  "Fed",
		Text:   "The resolution source is https://example.com/result.",
		Source: "https://example.com/result",
	})
	if strings.Contains(text[0], "Source:") {
		t.Fatalf("%q", text[0])
	}
	got, n := MarketFromReply(text[0])
	if n != 1 || got != "Fed" {
		t.Fatalf("reply n=%d %q", n, got)
	}
}

func TestFormatRulesReportEmpty(t *testing.T) {
	text := FormatRulesReport(RulesReport{Title: "Quiet market"})
	if len(text) != 1 || !strings.Contains(text[0], "No rules text on this market.") || !strings.Contains(text[0], "Rules") {
		t.Fatalf("%q", text)
	}
	got, n := MarketFromReply(text[0])
	if n != 1 || got != "Quiet market" {
		t.Fatalf("reply n=%d %q", n, got)
	}
}

func TestFormatRulesReportSplitsLongText(t *testing.T) {
	para := strings.Repeat("resolves ", 800)
	text := FormatRulesReport(RulesReport{Title: "Long", Text: para, Source: "https://example.com/src"})
	if len(text) < 2 {
		t.Fatalf("expected split, got %d (%d bytes first)", len(text), len(text[0]))
	}
	for i, chunk := range text {
		if len(chunk) > 4096 {
			t.Fatalf("chunk %d is %d bytes", i, len(chunk))
		}
	}
	if !strings.Contains(text[0], "Long\nRules") || !strings.Contains(text[len(text)-1], "Source:") {
		t.Fatalf("%q ... %q", text[0][:80], text[len(text)-1][len(text[len(text)-1])-40:])
	}
}

func TestCleanRulesText(t *testing.T) {
	got := cleanRulesText("<p>Resolves to &quot;Yes&quot;.<br>See <a href=\"https://example.com\">the site</a>.</p>")
	want := "Resolves to \"Yes\".\nSee the site (https://example.com)."
	if got != want {
		t.Fatalf("%q", got)
	}
}

func TestFetchRulesReport(t *testing.T) {
	api := &fakeRulesAPI{
		hit: polymarket.SearchMarket{Market: polymarket.Market{
			ConditionID: "0xabc",
			Question:    "Will it happen?",
			Slug:        "will-it",
			URL:         "https://polymarket.com/event/ev/will-it",
		}},
		rules: polymarket.MarketRules{
			Description:      "Resolves to Yes.",
			ResolutionSource: "https://example.com",
		},
	}
	rep, err := FetchRulesReport(context.Background(), api, "https://polymarket.com/event/ev/will-it", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Title != "Will it happen?" || rep.Slug != "will-it" || rep.Text != "Resolves to Yes." || rep.Source != "https://example.com" {
		t.Fatalf("%+v", rep)
	}
	if api.condition != "0xabc" {
		t.Fatalf("condition %q", api.condition)
	}
}

type fakeRulesAPI struct {
	hit       polymarket.SearchMarket
	rules     polymarket.MarketRules
	condition string
}

func (f *fakeRulesAPI) FindMarket(context.Context, string) (polymarket.SearchMarket, error) {
	return f.hit, nil
}

func (f *fakeRulesAPI) SearchMarkets(context.Context, string) ([]polymarket.SearchMarket, error) {
	return []polymarket.SearchMarket{f.hit}, nil
}

func (f *fakeRulesAPI) FetchPositions(context.Context, polymarket.FetchPositionsOptions) ([]polymarket.Position, error) {
	return nil, nil
}

func (f *fakeRulesAPI) FetchMarketRules(_ context.Context, conditionID string) (polymarket.MarketRules, error) {
	f.condition = conditionID
	return f.rules, nil
}
