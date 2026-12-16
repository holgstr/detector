package alert

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/holgstr/detector/internal/pascal"
	"github.com/holgstr/detector/internal/polymarket"
)

type recordingPascal struct {
	fakePascal
	calls []string
	fail  bool
}

func (r *recordingPascal) TextSearch(ctx context.Context, q string) ([]pascal.Market, error) {
	r.calls = append(r.calls, q)
	if r.fail && utf8.RuneCountInString(q) > pascal.MaxTextSearchRunes {
		return nil, fmt.Errorf("query too long: max=%d", pascal.MaxTextSearchRunes)
	}
	return r.fakePascal.TextSearch(ctx, q)
}

type fakePascal struct {
	hits   []pascal.Market
	event  []pascal.Market
	symbol []pascal.Market
	books  map[string]pascal.Book
	only   string
}

func (f fakePascal) TextSearch(_ context.Context, q string) ([]pascal.Market, error) {
	if f.only != "" && q != f.only {
		return nil, nil
	}
	return f.hits, nil
}
func (f fakePascal) MarketsBySymbols(context.Context, []string) ([]pascal.Market, error) {
	return f.symbol, nil
}
func (f fakePascal) MarketsByEvent(context.Context, string) ([]pascal.Market, error) {
	return f.event, nil
}
func (f fakePascal) Books(context.Context, []string) (map[string]pascal.Book, error) {
	return f.books, nil
}

func TestFetchPascalOBEvent(t *testing.T) {
	api := fakePascal{
		hits: []pascal.Market{
			{Symbol: "FL_GOV_2026.REP", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Republicans", MarkPrice: 0.77, TickMin: 0.001},
			{Symbol: "FL_GOV_2026.DEM", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Democrats", MarkPrice: 0.23, TickMin: 0.001},
		},
		event: []pascal.Market{
			{Symbol: "FL_GOV_2026.DEM", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Democrats", MarkPrice: 0.23, TickMin: 0.001},
			{Symbol: "FL_GOV_2026.REP", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Republicans", MarkPrice: 0.77, TickMin: 0.001},
			{Symbol: "FL_GOV_2026.OLD", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Old", Resolved: true},
		},
		books: map[string]pascal.Book{
			"FL_GOV_2026.REP": {
				Asks: []pascal.Level{{Price: 0.78, Size: 10}, {Price: 0.79, Size: 11}, {Price: 0.80, Size: 12}, {Price: 0.81, Size: 13}, {Price: 0.90, Size: 99}},
				Bids: []pascal.Level{{Price: 0.76, Size: 20}},
			},
			"FL_GOV_2026.DEM": {
				Asks: []pascal.Level{{Price: 0.24, Size: 5}},
				Bids: []pascal.Level{{Price: 0.22, Size: 6}},
			},
		},
	}
	rep, err := FetchPascalOB(context.Background(), api, "florida governor")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Title != "Florida Governor Winner" || len(rep.Books) != 2 {
		t.Fatalf("%+v", rep)
	}
	if rep.Books[0].Outcome != "Republicans" || len(rep.Books[0].Asks) != 4 || rep.Books[0].Asks[3].Price != 0.81 {
		t.Fatalf("depth %+v", rep.Books[0])
	}
	text := FormatPascalOB(rep)
	wantBits := []string{"Florida Governor Winner", "REPUBLICANS", "DEMOCRATS", "78.0¢", "76.0¢", "- - -"}
	for _, bit := range wantBits {
		if !strings.Contains(text, bit) {
			t.Fatalf("missing %q in\n%s", bit, text)
		}
	}
	if strings.Contains(text, "90.0¢") || strings.Contains(text, "OLD") {
		t.Fatalf("extra level or resolved outcome leaked:\n%s", text)
	}
}

func TestFetchPascalOBPolymarketQuestion(t *testing.T) {
	api := fakePascal{
		only: "nevada governor",
		hits: []pascal.Market{
			{Symbol: "NV_GOV_2026.DEM", EventCode: "NV_GOV_2026", Event: "Nevada Governor Winner", Name: "Democrats"},
			{Symbol: "NV_GOV_2026.REP", EventCode: "NV_GOV_2026", Event: "Nevada Governor Winner", Name: "Republicans"},
		},
		books: map[string]pascal.Book{
			"NV_GOV_2026.REP": {Bids: []pascal.Level{{Price: 0.55, Size: 10}}},
		},
	}
	rep, err := FetchPascalOB(context.Background(), api, "Will the Republicans win the Nevada governor race")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Books) != 1 || rep.Books[0].Outcome != "Republicans" || rep.Title != "Nevada Governor Winner" {
		t.Fatalf("%+v", rep)
	}
}

func TestFetchPascalOBPolymarketURL(t *testing.T) {
	api := fakePascal{
		only: "south carolina senate",
		hits: []pascal.Market{
			{Symbol: "SC_SENATE_2026.DEM", EventCode: "SC_SENATE_2026", Event: "South Carolina Senate Winner", Name: "Democrats"},
			{Symbol: "SC_SENATE_2026.REP", EventCode: "SC_SENATE_2026", Event: "South Carolina Senate Winner", Name: "Republicans"},
		},
		event: []pascal.Market{
			{Symbol: "SC_SENATE_2026.DEM", EventCode: "SC_SENATE_2026", Event: "South Carolina Senate Winner", Name: "Democrats"},
			{Symbol: "SC_SENATE_2026.REP", EventCode: "SC_SENATE_2026", Event: "South Carolina Senate Winner", Name: "Republicans"},
		},
		books: map[string]pascal.Book{
			"SC_SENATE_2026.DEM": {Bids: []pascal.Level{{Price: 0.40, Size: 10}}},
			"SC_SENATE_2026.REP": {Bids: []pascal.Level{{Price: 0.60, Size: 12}}},
		},
	}
	url := "https://polymarket.com/event/south-carolina-senate-2026/will-the-democrats-win-the-south-carolina-senate-race-in-2026"
	rep, err := FetchPascalOB(context.Background(), api, url)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Title != "South Carolina Senate Winner" || len(rep.Books) != 2 {
		t.Fatalf("%+v", rep)
	}
}

func TestFetchPascalOBLongQuestion(t *testing.T) {
	api := &recordingPascal{
		fail: true,
		fakePascal: fakePascal{
			only: "nevada governor",
			hits: []pascal.Market{
				{Symbol: "NV_GOV_2026.DEM", EventCode: "NV_GOV_2026", Event: "Nevada Governor Winner", Name: "Democrats"},
				{Symbol: "NV_GOV_2026.REP", EventCode: "NV_GOV_2026", Event: "Nevada Governor Winner", Name: "Republicans"},
			},
			books: map[string]pascal.Book{
				"NV_GOV_2026.REP": {Bids: []pascal.Level{{Price: 0.55, Size: 10}}},
			},
		},
	}
	q := "Will the Republicans win the Nevada governor race"
	rep, err := FetchPascalOB(context.Background(), api, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Books) != 1 || rep.Books[0].Outcome != "Republicans" {
		t.Fatalf("%+v", rep)
	}
	for _, call := range api.calls {
		if utf8.RuneCountInString(call) > pascal.MaxTextSearchRunes {
			t.Fatalf("search %q is longer than Pascal allows", call)
		}
	}
	if len(api.calls) != 1 || api.calls[0] != "nevada governor" {
		t.Fatalf("calls %q", api.calls)
	}
}

func TestFetchPascalOBShortWordingFallback(t *testing.T) {
	api := &recordingPascal{fakePascal: fakePascal{
		only: "nv gov republicans",
		hits: []pascal.Market{
			{Symbol: "NV_GOV_2026.REP", EventCode: "NV_GOV_2026", Event: "Nevada Governor Winner", Name: "NV gov Republicans"},
		},
		books: map[string]pascal.Book{
			"NV_GOV_2026.REP": {Bids: []pascal.Level{{Price: 0.55, Size: 10}}},
		},
	}}
	rep, err := FetchPascalOB(context.Background(), api, "nv gov republicans")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Books) != 1 || rep.Books[0].Outcome != "NV gov Republicans" {
		t.Fatalf("%+v calls %q", rep, api.calls)
	}
	if len(api.calls) != 2 || api.calls[0] != "nv gov" || api.calls[1] != "nv gov republicans" {
		t.Fatalf("calls %q", api.calls)
	}
}

func TestFormatPascalOBMessagesFitTelegram(t *testing.T) {
	books := make([]polymarket.OutcomeBook, 40)
	for i := range books {
		books[i] = polymarket.OutcomeBook{
			Outcome: fmt.Sprintf("Candidate %02d", i),
			Tick:    0.001,
			Bids: []polymarket.BookLevel{
				{Price: 0.11, Size: 100}, {Price: 0.10, Size: 200},
				{Price: 0.09, Size: 300}, {Price: 0.08, Size: 400},
			},
			Asks: []polymarket.BookLevel{
				{Price: 0.12, Size: 100}, {Price: 0.13, Size: 200},
				{Price: 0.14, Size: 300}, {Price: 0.15, Size: 400},
			},
		}
	}
	rep := OBReport{Title: "2027 French presidential election ballot", Books: books}
	full := FormatPascalOB(rep)
	msgs := FormatPascalOBMessages(rep)
	if len(full) <= telegramChunk {
		t.Fatalf("fixture should exceed one message, len %d", len(full))
	}
	if len(msgs) < 2 {
		t.Fatal("expected a split")
	}
	seen := map[string]bool{}
	for i, msg := range msgs {
		if len(msg) > 4096 {
			t.Fatalf("chunk %d len %d", i, len(msg))
		}
		if !strings.HasPrefix(msg, rep.Title) {
			t.Fatalf("chunk %d: %q", i, msg[:40])
		}
		if i > 0 && !strings.Contains(msg, "(cont.)") {
			t.Fatalf("chunk %d missing continuation", i)
		}
		for _, book := range books {
			if strings.Contains(msg, strings.ToUpper(book.Outcome)) {
				seen[book.Outcome] = true
			}
		}
	}
	if len(seen) != len(books) {
		t.Fatalf("saw %d of %d outcomes", len(seen), len(books))
	}

	one := OBReport{Title: "Florida Governor Winner", Books: books[:1]}
	if got := FormatPascalOBMessages(one); len(got) != 1 || got[0] != FormatPascalOB(one) {
		t.Fatalf("%q", got)
	}
}

func TestFetchPascalOBSymbol(t *testing.T) {
	api := fakePascal{
		symbol: []pascal.Market{
			{Symbol: "FL_GOV_2026.DEM", EventCode: "FL_GOV_2026", Event: "Florida Governor Winner", Name: "Democrats", TickMin: 0.001},
		},
		books: map[string]pascal.Book{
			"FL_GOV_2026.DEM": {Bids: []pascal.Level{{Price: 0.22, Size: 6}}},
		},
	}
	rep, err := FetchPascalOB(context.Background(), api, "fl_gov_2026.dem")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Books) != 1 || rep.Books[0].Outcome != "Democrats" {
		t.Fatalf("%+v", rep)
	}
}
