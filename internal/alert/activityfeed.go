package alert

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
)

const (
	maxActivityShow   = 25
	minActivityWindow = time.Minute
	maxActivityWindow = 7 * 24 * time.Hour
)

// ActivityFill is one row of the public activity tape.
type ActivityFill struct {
	Name      string
	Verb      string
	Outcome   string
	Title     string
	Price     float64
	USD       float64
	Timestamp int64
}

// ActivityFeedReport is /activity output: the polymarket.com/activity tape.
// Window 0 is the live page (newest fills). A window that holds more than
// maxActivityShow fills keeps the largest ones.
type ActivityFeedReport struct {
	Window    time.Duration
	MinUSD    float64
	Now       time.Time
	Total     int
	Truncated bool
	Capped    bool
	Largest   bool
	Fills     []ActivityFill
}

type tradeFeedLookup interface {
	FetchTradeFeed(ctx context.Context, opt polymarket.FetchTradeFeedOptions) ([]polymarket.Trade, bool, error)
}

// FetchActivityFeed loads the public taker tape and builds the chat report.
// minUSD is the chat /minsize floor. Zero leaves the API default and, on the
// live page, does not drop small fills.
func FetchActivityFeed(ctx context.Context, api tradeFeedLookup, window time.Duration, minUSD float64) (ActivityFeedReport, error) {
	now := time.Now()
	opt := polymarket.FetchTradeFeedOptions{MinCash: minUSD}
	since := int64(0)
	if window > 0 {
		window = clampActivityWindow(window)
		since = now.Add(-window).Unix()
		opt.Since = since
	}
	empty := ActivityFeedReport{Window: window, MinUSD: minUSD, Now: now}
	if api == nil {
		return empty, fmt.Errorf("activity feed unavailable")
	}
	trades, truncated, err := api.FetchTradeFeed(ctx, opt)
	if err != nil && len(trades) == 0 {
		empty.Truncated = truncated
		return empty, err
	}
	rep := BuildActivityFeed(trades, window, since, minUSD, truncated, now)
	return rep, err
}

func clampActivityWindow(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	if d < minActivityWindow {
		return minActivityWindow
	}
	if d > maxActivityWindow {
		return maxActivityWindow
	}
	return d
}

// BuildActivityFeed keeps fills inside the window at or above minUSD.
// The live page (window 0) is the newest maxActivityShow rows.
// A window with more than that shows the largest, still newest-first.
func BuildActivityFeed(trades []polymarket.Trade, window time.Duration, since int64, minUSD float64, truncated bool, now time.Time) ActivityFeedReport {
	if now.IsZero() {
		now = time.Now()
	}
	rep := ActivityFeedReport{
		Window:    window,
		MinUSD:    minUSD,
		Now:       now,
		Truncated: truncated,
	}
	fills := make([]ActivityFill, 0, len(trades))
	for _, t := range trades {
		if since > 0 && t.Timestamp < since {
			continue
		}
		usd := t.Size * t.Price
		if minUSD > 0 && usd+1e-6 < minUSD {
			continue
		}
		fills = append(fills, activityFill(t, usd))
	}
	rep.Total = len(fills)
	if window > 0 && len(fills) > maxActivityShow {
		sort.SliceStable(fills, func(i, j int) bool {
			if fills[i].USD != fills[j].USD {
				return fills[i].USD > fills[j].USD
			}
			return fills[i].Timestamp > fills[j].Timestamp
		})
		fills = fills[:maxActivityShow]
		rep.Largest = true
		rep.Capped = true
	}
	sort.SliceStable(fills, func(i, j int) bool {
		if fills[i].Timestamp != fills[j].Timestamp {
			return fills[i].Timestamp > fills[j].Timestamp
		}
		return fills[i].USD > fills[j].USD
	})
	if window <= 0 && len(fills) > maxActivityShow {
		fills = fills[:maxActivityShow]
		rep.Capped = true
	}
	rep.Fills = fills
	return rep
}

func activityFill(t polymarket.Trade, usd float64) ActivityFill {
	verb := "bought"
	if strings.EqualFold(strings.TrimSpace(t.Side), "SELL") {
		verb = "sold"
	}
	outcome := strings.TrimSpace(t.Outcome)
	if outcome == "" {
		outcome = "—"
	}
	title := strings.TrimSpace(t.Title)
	if title == "" {
		title = strings.TrimSpace(t.Slug)
	}
	if title == "" {
		title = "—"
	}
	return ActivityFill{
		Name:      activityTraderName(t),
		Verb:      verb,
		Outcome:   outcome,
		Title:     title,
		Price:     t.Price,
		USD:       usd,
		Timestamp: t.Timestamp,
	}
}

func activityTraderName(t polymarket.Trade) string {
	if n := usableActivityName(t.Name); n != "" {
		return n
	}
	if n := usableActivityName(t.Pseudonym); n != "" {
		return n
	}
	if n := shortWallet(t.ProxyWallet); n != "" {
		return n
	}
	return "—"
}

func usableActivityName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 32 {
		return ""
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "0x") || strings.Contains(low, "0x") {
		return ""
	}
	return s
}

// FormatActivityFeed is one or more Telegram bodies (split under the 4096 cap).
func FormatActivityFeed(r ActivityFeedReport) []string {
	head := activityFeedHead(r)
	if len(r.Fills) == 0 {
		body := "No fills"
		if r.Window > 0 {
			body += " in the last " + formatWindow(r.Window)
		}
		if r.MinUSD > 0 {
			body += " at " + formatUSD(r.MinUSD) + "+"
		}
		body += "."
		if head != "" {
			body = head + "\n" + body
		}
		if r.Truncated {
			body += "\n" + activityTruncNote()
		}
		return []string{body}
	}

	var blocks []string
	for _, f := range r.Fills {
		line := fmt.Sprintf("%s %s %s at %s (%s)", f.Name, f.Verb, f.Outcome, formatCents(f.Price), formatUSD(f.USD))
		meta := f.Title
		if ago := formatAgo(f.Timestamp, r.Now); ago != "" {
			meta += " · " + ago
		}
		blocks = append(blocks, line+"\n"+meta)
	}
	if r.Truncated {
		note := activityTruncNote()
		if head != "" {
			head += "\n" + note
		} else {
			head = note
		}
	}
	return chunkTelegram(head, blocks)
}

func activityFeedHead(r ActivityFeedReport) string {
	var parts []string
	if r.Largest {
		parts = append(parts, fmt.Sprintf("Largest %d of %d", len(r.Fills), r.Total))
	} else {
		parts = append(parts, "Activity")
	}
	if r.Window > 0 {
		parts = append(parts, "last "+formatWindow(r.Window))
	}
	if r.MinUSD > 0 {
		parts = append(parts, "min "+formatUSD(r.MinUSD))
	}
	head := strings.Join(parts, " · ")
	if r.Capped && !r.Largest {
		head += fmt.Sprintf("\n(Showing the %d most recent.)", len(r.Fills))
	}
	return head
}

func activityTruncNote() string {
	return "(Tape truncated — older fills in this window were not loaded. Try a shorter window or a higher /minsize.)"
}
