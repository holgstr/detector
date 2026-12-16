package alert

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/holgstr/detector/internal/pascal"
	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/venuequery"
)

type pascalBookAPI interface {
	TextSearch(ctx context.Context, query string) ([]pascal.Market, error)
	MarketsBySymbols(ctx context.Context, symbols []string) ([]pascal.Market, error)
	MarketsByEvent(ctx context.Context, event string) ([]pascal.Market, error)
	Books(ctx context.Context, symbols []string) (map[string]pascal.Book, error)
}

// FetchPascalOB resolves a Pascal event or outcome and loads the inside of each book.
func FetchPascalOB(ctx context.Context, api pascalBookAPI, query string) (OBReport, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return OBReport{}, fmt.Errorf("empty query")
	}
	markets, err := resolvePascalMarkets(ctx, api, query)
	if err != nil {
		return OBReport{Query: query}, err
	}
	sort.SliceStable(markets, func(i, j int) bool {
		if markets[i].MarkPrice != markets[j].MarkPrice {
			return markets[i].MarkPrice > markets[j].MarkPrice
		}
		return markets[i].Name < markets[j].Name
	})
	if len(markets) > 50 {
		markets = markets[:50]
	}
	syms := make([]string, len(markets))
	for i, m := range markets {
		syms[i] = m.Symbol
	}
	books, err := api.Books(ctx, syms)
	rep := OBReport{
		Query: query,
		Title: pascalTitle(markets),
		Slug:  markets[0].EventCode,
		Books: pascalBooks(markets, books),
	}
	return rep, err
}

func resolvePascalMarkets(ctx context.Context, api pascalBookAPI, query string) ([]pascal.Market, error) {
	if looksLikePascalSymbol(query) {
		found, err := api.MarketsBySymbols(ctx, []string{strings.ToUpper(query)})
		if err == nil {
			var live []pascal.Market
			resolved := false
			for _, m := range found {
				if strings.EqualFold(m.Symbol, query) {
					if m.Resolved {
						resolved = true
						continue
					}
					live = append(live, m)
				}
			}
			if len(live) > 0 {
				return live, nil
			}
			if resolved {
				return nil, fmt.Errorf("%q is resolved, not a live Pascal market", query)
			}
		}
	}

	query = venuequery.SubjectQuery(query)
	if utf8.RuneCountInString(query) < 3 {
		return nil, fmt.Errorf("short query")
	}
	hits, err := searchPascal(ctx, api, query)
	if err != nil {
		return nil, err
	}
	pick, err := pascal.PickMarkets(query, hits)
	if err != nil {
		return nil, err
	}
	markets := pick.Markets
	if pick.ExpandEvent && pick.EventCode != "" {
		all, evErr := api.MarketsByEvent(ctx, pick.EventCode)
		if evErr == nil {
			var live []pascal.Market
			for _, m := range all {
				if !m.Resolved && m.EventCode == pick.EventCode {
					live = append(live, m)
				}
			}
			if len(live) > 0 {
				markets = live
			}
		}
	}
	if len(markets) == 0 {
		return nil, fmt.Errorf("no live Pascal market matching %q", query)
	}
	return markets, nil
}

// searchPascal asks Pascal for the subject ("nevada governor"), not the full
// Polymarket question. Pascal misses the event when leftover words are not
// in the event title. The original wording is a fallback only when it still
// fits in Pascal's 32-character search limit. Clipping a question cuts off
// the subject, and sending it whole is rejected ("query too long").
func searchPascal(ctx context.Context, api pascalBookAPI, query string) ([]pascal.Market, error) {
	primary := pascal.ClipQuery(venuequery.SearchQuery(query))
	if primary == "" {
		primary = pascal.ClipQuery(query)
	}
	hits, err := api.TextSearch(ctx, primary)
	if err != nil {
		return nil, err
	}
	if _, perr := pascal.PickMarkets(query, hits); perr == nil {
		return hits, nil
	}
	full := strings.TrimSpace(query)
	if full == primary || utf8.RuneCountInString(full) > pascal.MaxTextSearchRunes {
		return hits, nil
	}
	more, err := api.TextSearch(ctx, full)
	if err != nil {
		return hits, nil
	}
	if _, perr := pascal.PickMarkets(query, more); perr == nil {
		return more, nil
	}
	if len(hits) == 0 {
		return more, nil
	}
	return hits, nil
}

func pascalTitle(markets []pascal.Market) string {
	if len(markets) == 0 {
		return ""
	}
	if t := strings.TrimSpace(markets[0].Event); t != "" {
		return t
	}
	return markets[0].EventCode
}

func pascalBooks(markets []pascal.Market, books map[string]pascal.Book) []polymarket.OutcomeBook {
	out := make([]polymarket.OutcomeBook, 0, len(markets))
	for _, m := range markets {
		b, ok := books[m.Symbol]
		if !ok {
			for sym, book := range books {
				if strings.EqualFold(sym, m.Symbol) {
					b = book
					ok = true
					break
				}
			}
		}
		if !ok {
			continue
		}
		name := m.Name
		if name == "" {
			name = m.Symbol
		}
		tick := m.TickMin
		if tick <= 0 {
			tick = 0.01
		}
		out = append(out, polymarket.OutcomeBook{
			Outcome: name,
			Tick:    tick,
			Bids:    pascalSide(b.Bids),
			Asks:    pascalSide(b.Asks),
		})
	}
	return out
}

func pascalSide(levels []pascal.Level) []polymarket.BookLevel {
	if len(levels) > polymarket.OrderBookDepth {
		levels = levels[:polymarket.OrderBookDepth]
	}
	out := make([]polymarket.BookLevel, 0, len(levels))
	for _, lv := range levels {
		if lv.Size <= 0 || lv.Price <= 0 {
			continue
		}
		out = append(out, polymarket.BookLevel{Price: lv.Price, Size: lv.Size})
	}
	return out
}

func looksLikePascalSymbol(s string) bool {
	s = strings.TrimSpace(s)
	i := strings.IndexByte(s, '.')
	if i <= 0 || i == len(s)-1 || strings.ContainsAny(s, " \t/") {
		return false
	}
	return strings.Count(s, ".") == 1
}

// FormatPascalOB is the Telegram body for /obp.
// Every outcome in the event is shown. A lone Yes book omits the side name.
func FormatPascalOB(r OBReport) string {
	title, sections := pascalOBParts(r)
	var b strings.Builder
	b.WriteString(title)
	for _, section := range sections {
		b.WriteString(section)
	}
	return b.String()
}

// FormatPascalOBMessages is FormatPascalOB split under Telegram's message cap.
// Each part starts with the event title. Later parts are marked "(cont.)".
func FormatPascalOBMessages(r OBReport) []string {
	title, sections := pascalOBParts(r)
	if len(sections) == 0 {
		if title == "" {
			return nil
		}
		return []string{title}
	}
	var chunks []string
	var b strings.Builder
	start := func(cont bool) {
		b.Reset()
		b.WriteString(title)
		if cont {
			b.WriteString(" (cont.)")
		}
	}
	start(false)
	for _, section := range sections {
		if b.Len() > len(title) && b.Len()+len(section) > telegramChunk {
			chunks = append(chunks, b.String())
			start(true)
		}
		b.WriteString(section)
	}
	if b.Len() > 0 {
		chunks = append(chunks, b.String())
	}
	return chunks
}

func pascalOBParts(r OBReport) (title string, sections []string) {
	title = strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(r.Query)
	}
	if len(r.Books) == 0 {
		return title, []string{"\n\nNo orders."}
	}
	nameOutcomes := !(len(r.Books) == 1 && isYesOutcome(r.Books[0].Outcome))
	sections = make([]string, 0, len(r.Books))
	for _, book := range r.Books {
		var b strings.Builder
		if nameOutcomes {
			b.WriteByte('\n')
			b.WriteString(strings.ToUpper(strings.TrimSpace(book.Outcome)))
		}
		b.WriteString(formatBookLadder(book))
		sections = append(sections, b.String())
	}
	return title, sections
}
