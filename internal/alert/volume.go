package alert

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

const (
	defaultVolumeWindow = 24 * time.Hour
	minVolumeWindow     = time.Minute
	maxVolumeWindow     = 90 * 24 * time.Hour
	volumeYear          = 365 * 24 * time.Hour
	volumeMonth         = 30 * 24 * time.Hour
	volumeWeek          = 7 * 24 * time.Hour
)

// VolumeReport is one market's traded volume over a window.
type VolumeReport struct {
	Query     string
	Title     string
	Slug      string
	URL       string
	Window    time.Duration
	Lifetime  bool
	USD       float64
	Truncated bool // custom window hit the trade-page budget
	Capped    bool // custom window was longer than maxVolumeWindow
}

type volumeAPI interface {
	posMarketAPI
	positionLookup
	FetchMarketVolume(ctx context.Context, conditionID string) (polymarket.MarketVolume, error)
	FetchTakerTrades(ctx context.Context, market string, start, end int64) ([]polymarket.Trade, bool, error)
}

// FetchVolumeReport resolves a market and its traded USDC volume.
// 24h, 7d, 30d, 1y, and all-time use Polymarket's published totals.
// Any other window sums taker fills (1m–90d).
func FetchVolumeReport(ctx context.Context, api volumeAPI, query string, window time.Duration, lifetime bool, wallets []sharps.Wallet) (VolumeReport, error) {
	query = strings.TrimSpace(query)
	rep := VolumeReport{Query: query, Window: window, Lifetime: lifetime}
	if !lifetime && window <= 0 {
		window = defaultVolumeWindow
		rep.Window = window
	}
	hit, err := resolvePosMarket(ctx, api, query, wallets)
	if err != nil {
		return rep, err
	}
	rep.Title = volumeTitle(hit)
	rep.Slug = hit.Market.Slug
	rep.URL = hit.Market.URL
	cid := strings.TrimSpace(hit.Market.ConditionID)
	if cid == "" {
		return rep, fmt.Errorf("no condition id for %q", query)
	}

	if field, ok := publishedVolumeField(window, lifetime); ok {
		stats, err := api.FetchMarketVolume(ctx, cid)
		if err != nil {
			return rep, err
		}
		rep.USD = field(stats)
		if lifetime {
			rep.Window = 0
		}
		return rep, nil
	}

	requested := window
	window = clampVolumeWindow(window)
	rep.Window = window
	rep.Capped = requested > maxVolumeWindow
	end := time.Now().Unix()
	start := end - int64(window/time.Second)
	trades, truncated, err := api.FetchTakerTrades(ctx, cid, start, end)
	if err != nil {
		return rep, err
	}
	rep.Truncated = truncated
	rep.USD = tradeNotional(trades)
	return rep, nil
}

func volumeTitle(hit polymarket.SearchMarket) string {
	if t := strings.TrimSpace(hit.Market.Question); t != "" {
		return t
	}
	if t := strings.TrimSpace(hit.GroupItemTitle); t != "" {
		return t
	}
	return strings.TrimSpace(hit.Market.Slug)
}

func publishedVolumeField(window time.Duration, lifetime bool) (func(polymarket.MarketVolume) float64, bool) {
	switch {
	case lifetime:
		return func(v polymarket.MarketVolume) float64 { return v.All }, true
	case window == defaultVolumeWindow:
		return func(v polymarket.MarketVolume) float64 { return v.Day }, true
	case window == volumeWeek:
		return func(v polymarket.MarketVolume) float64 { return v.Week }, true
	case window == volumeMonth:
		return func(v polymarket.MarketVolume) float64 { return v.Month }, true
	case window == volumeYear:
		return func(v polymarket.MarketVolume) float64 { return v.Year }, true
	default:
		return nil, false
	}
}

func clampVolumeWindow(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultVolumeWindow
	}
	if d < minVolumeWindow {
		return minVolumeWindow
	}
	if d > maxVolumeWindow {
		return maxVolumeWindow
	}
	return d
}

func tradeNotional(trades []polymarket.Trade) float64 {
	var usd float64
	for _, t := range trades {
		if t.Size <= 0 || t.Price <= 0 {
			continue
		}
		usd += t.Size * t.Price
	}
	return usd
}

// FormatVolumeReport is the Telegram body for /volume.
// The first line is the market name so a reply can reuse it.
func FormatVolumeReport(r VolumeReport) string {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(r.Slug)
	}
	if title == "" {
		title = strings.TrimSpace(r.Query)
	}
	var b strings.Builder
	b.WriteString(title)
	b.WriteByte('\n')
	b.WriteString(volumeWindowLabel(r))
	b.WriteString(" volume ")
	b.WriteString(FormatCompactVolume(r.USD))
	if r.Truncated {
		b.WriteString("\n(Feed truncated — try a shorter window.)")
	}
	if r.Capped {
		b.WriteString("\n(Custom windows stop at 90d.)")
	}
	return b.String()
}

func volumeWindowLabel(r VolumeReport) string {
	if r.Lifetime {
		return "all-time"
	}
	if r.Window == volumeYear {
		return "1y"
	}
	return FormatChartWindow(r.Window)
}

// FormatCompactVolume prints a USDC total as 12.4k, 3.4m, or 1.2b.
// A trailing .0 is dropped. Amounts under 1,000 stay a plain number.
func FormatCompactVolume(n float64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	if n == 0 {
		return "0"
	}
	switch {
	case n >= 999.95e6:
		return sign + compactScaled(n/1e9, "b")
	case n >= 999.95e3:
		return sign + compactScaled(n/1e6, "m")
	case n >= 999.5:
		return sign + compactScaled(n/1e3, "k")
	case n >= 10:
		return sign + fmt.Sprintf("%.0f", n)
	default:
		return sign + trimOneDecimal(n)
	}
}

func compactScaled(v float64, unit string) string {
	return trimOneDecimal(v) + unit
}

func trimOneDecimal(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}
