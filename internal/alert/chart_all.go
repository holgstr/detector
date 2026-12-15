package alert

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

type chartAllAPI interface {
	chartAPI
	FetchEventMarkets(ctx context.Context, eventSlug string) ([]polymarket.EventMarket, error)
	FetchTokenPriceHistory(ctx context.Context, tokenID string, start, end int64) (polymarket.PriceHistory, error)
}

type chartOption struct {
	name       string
	question   string
	condition  string
	token      string
	url        string
	slug       string
	eventTitle string
	eventSlug  string
	yes        float64
}

// FetchChartAll resolves a market the same way /chart does, then draws every
// live option on that event whose Yes price is at least 2¢. One qualifying
// option is the usual candle chart. Several are lines on one image.
func FetchChartAll(ctx context.Context, api chartAllAPI, query string, window time.Duration, wallets []sharps.Wallet) (ChartReport, error) {
	query = strings.TrimSpace(query)
	window = ClampChartWindow(window)
	rep := ChartReport{Query: query, Window: window}
	if query == "" {
		return rep, fmt.Errorf("empty market query")
	}
	hit, err := resolvePosMarket(ctx, api, query, wallets)
	if err != nil {
		return rep, err
	}
	opts, skippedFloor, err := chartAllOptions(ctx, api, hit)
	if err != nil {
		return rep, err
	}
	if len(opts) == 0 {
		if skippedFloor {
			return rep, ErrChartFloor
		}
		return rep, ErrNoPriceHistory
	}
	_, bucket := ChartStep(window)
	rep.Bucket = bucket
	end := time.Now().Unix()
	start := end - int64(window/time.Second)
	kept, idxs, below, ferr := fetchChartSeries(ctx, api, opts, start, end)
	if len(kept) == 0 {
		if ferr != nil {
			return rep, ferr
		}
		if skippedFloor || below > 0 {
			return rep, ErrChartFloor
		}
		return rep, ErrNoPriceHistory
	}
	if len(kept) == 1 {
		return finishSingleChart(ctx, api, rep, opts[idxs[0]], kept[0], start, end, bucket)
	}
	rep.Title = chartAllTitle(hit, opts)
	rep.Slug = firstEventSlug(hit, opts)
	rep.URL = chartAllURL(rep.Slug, opts, idxs)
	rep.Series = kept
	png, err := RenderMulti(rep, start, end)
	if err != nil {
		return rep, err
	}
	rep.PNG = png
	return rep, nil
}

func chartAllOptions(ctx context.Context, api chartAllAPI, hit polymarket.SearchMarket) ([]chartOption, bool, error) {
	slug := strings.TrimSpace(hit.Market.EventSlug)
	var markets []polymarket.EventMarket
	if slug != "" {
		var err error
		markets, err = api.FetchEventMarkets(ctx, slug)
		if err != nil {
			return nil, false, err
		}
	}
	if len(markets) == 0 {
		return []chartOption{optionFromHit(hit)}, false, nil
	}
	skipped := false
	seen := make(map[string]struct{}, len(markets))
	out := make([]chartOption, 0, len(markets))
	for _, m := range markets {
		if m.YesPrice > 0 && m.YesPrice < chartMinPrice {
			skipped = true
			continue
		}
		o := optionFromEvent(m)
		key := strings.ToLower(o.condition)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, o)
	}
	return out, skipped, nil
}

func optionFromHit(hit polymarket.SearchMarket) chartOption {
	return chartOption{
		name:       chartTitle(hit),
		question:   chartTitle(hit),
		condition:  strings.TrimSpace(hit.Market.ConditionID),
		token:      yesTokenID(hit.Market),
		url:        hit.Market.URL,
		slug:       hit.Market.Slug,
		eventTitle: strings.TrimSpace(hit.EventTitle),
		eventSlug:  strings.TrimSpace(hit.Market.EventSlug),
	}
}

func optionFromEvent(m polymarket.EventMarket) chartOption {
	name := strings.TrimSpace(m.GroupItemTitle)
	question := strings.TrimSpace(m.Market.Question)
	if name == "" {
		name = question
	}
	if question == "" {
		question = name
	}
	return chartOption{
		name:       name,
		question:   question,
		condition:  strings.TrimSpace(m.Market.ConditionID),
		token:      yesTokenID(m.Market),
		url:        m.Market.URL,
		slug:       m.Market.Slug,
		eventTitle: strings.TrimSpace(m.EventTitle),
		eventSlug:  strings.TrimSpace(m.Market.EventSlug),
		yes:        m.YesPrice,
	}
}

func yesTokenID(m polymarket.Market) string {
	if len(m.TokenIDs) == 0 {
		return ""
	}
	idx := 0
	for i, name := range m.Outcomes {
		if strings.EqualFold(strings.TrimSpace(name), "yes") {
			idx = i
			break
		}
	}
	if idx >= len(m.TokenIDs) {
		idx = 0
	}
	return strings.TrimSpace(m.TokenIDs[idx])
}

type seriesFetch struct {
	series ChartSeries
	below  bool
	err    error
}

func fetchChartSeries(ctx context.Context, api chartAllAPI, opts []chartOption, start, end int64) ([]ChartSeries, []int, int, error) {
	got := make([]seriesFetch, len(opts))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, o := range opts {
		wg.Add(1)
		go func(i int, o chartOption) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				got[i].err = ctx.Err()
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()
			hist, err := fetchOptionHistory(ctx, api, o, start, end)
			if err != nil {
				got[i].err = err
				return
			}
			if len(hist.Points) == 0 {
				return
			}
			last := hist.Points[len(hist.Points)-1].Price
			if last < chartMinPrice {
				got[i].below = true
				return
			}
			name := strings.TrimSpace(o.name)
			if name == "" {
				name = "Yes"
			}
			got[i].series = ChartSeries{Name: name, Points: hist.Points, Last: last}
		}(i, o)
	}
	wg.Wait()
	kept := make([]ChartSeries, 0, len(got))
	idxs := make([]int, 0, len(got))
	below := 0
	var ferr error
	for i, row := range got {
		if len(row.series.Points) > 0 && row.series.Last >= chartMinPrice {
			kept = append(kept, row.series)
			idxs = append(idxs, i)
			continue
		}
		if row.below {
			below++
			continue
		}
		if row.err != nil && ferr == nil {
			ferr = row.err
		}
	}
	return kept, idxs, below, ferr
}

func fetchOptionHistory(ctx context.Context, api chartAllAPI, o chartOption, start, end int64) (polymarket.PriceHistory, error) {
	if strings.TrimSpace(o.token) != "" {
		return api.FetchTokenPriceHistory(ctx, o.token, start, end)
	}
	return api.FetchYesPriceHistory(ctx, o.condition, start, end, 1)
}

func finishSingleChart(ctx context.Context, api chartAllAPI, rep ChartReport, o chartOption, s ChartSeries, start, end int64, bucket time.Duration) (ChartReport, error) {
	rep.Title = strings.TrimSpace(o.question)
	if rep.Title == "" {
		rep.Title = s.Name
	}
	rep.Slug = o.slug
	rep.URL = o.url
	rep.Outcome = "Yes"
	rep.Candles = BuildCandles(s.Points, start, end, bucket)
	if len(rep.Candles) == 0 {
		return rep, ErrNoPriceHistory
	}
	if books, err := api.FetchOutcomeBooks(ctx, o.condition); err == nil {
		rep.Books = books
	}
	png, err := RenderCandles(rep, start, end)
	if err != nil {
		return rep, err
	}
	rep.PNG = png
	return rep, nil
}

func chartAllTitle(hit polymarket.SearchMarket, opts []chartOption) string {
	for _, o := range opts {
		if t := strings.TrimSpace(o.eventTitle); t != "" {
			return t
		}
	}
	if t := strings.TrimSpace(hit.EventTitle); t != "" {
		return t
	}
	return chartTitle(hit)
}

func firstEventSlug(hit polymarket.SearchMarket, opts []chartOption) string {
	if s := strings.TrimSpace(hit.Market.EventSlug); s != "" {
		return s
	}
	for _, o := range opts {
		if s := strings.TrimSpace(o.eventSlug); s != "" {
			return s
		}
	}
	return ""
}

func chartAllURL(eventSlug string, opts []chartOption, idxs []int) string {
	if eventSlug != "" {
		return "https://polymarket.com/event/" + eventSlug
	}
	for _, i := range idxs {
		if i >= 0 && i < len(opts) && strings.TrimSpace(opts[i].url) != "" {
			return opts[i].url
		}
	}
	return ""
}
