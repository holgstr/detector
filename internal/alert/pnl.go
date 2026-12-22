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
	minPnLWindow = time.Hour
	maxPnLWindow = 365 * 24 * time.Hour
)

// PnLUsage is the reply when /pnl has neither a window nor a market.
const PnLUsage = "Usage: /pnl <trader> <window> — marked PnL over that window (12h, 1d, 1w, all).\n/pnl <trader> <market> — total profit on that market since the position opened, netted across every option on the event (each party in an election). A reply that names one market, or the last market, fills it in."

// AccountPnL is one wallet's marked PnL over a window, or all-time when Lifetime is set.
type AccountPnL struct {
	Name         string
	Window       time.Duration
	Lifetime     bool
	PnL          float64
	From         int64
	To           int64
	Partial      bool
	RealizedOnly bool
}

// MarketPnL is one wallet's cumulative profit on one market, netted across
// every option on that event.
type MarketPnL struct {
	Name        string
	Title       string
	Slug        string
	URL         string
	Query       string
	PnL         float64
	HasPosition bool
}

type userPnLAPI interface {
	FetchUserPnL(ctx context.Context, user, interval, fidelity string) (polymarket.UserPnLSeries, error)
}

type pnlMarketAPI interface {
	posMarketAPI
	positionLookup
	ResolveMarket(ctx context.Context, input string) (polymarket.Market, error)
	FetchEventListing(ctx context.Context, eventSlug string) (polymarket.EventListing, error)
}

// AccountPnLRequest picks the /v2/user-pnl interval and fidelity that cover window.
func AccountPnLRequest(window time.Duration, lifetime bool) (interval, fidelity string) {
	if lifetime {
		return "all", "1d"
	}
	switch {
	case window <= 6*time.Hour:
		return "6h", "1h"
	case window <= 12*time.Hour:
		return "12h", "1h"
	case window <= 24*time.Hour:
		return "1d", "1h"
	case window <= 7*24*time.Hour:
		return "1w", "1h"
	case window <= 31*24*time.Hour:
		return "1m", "3h"
	default:
		return "all", "1d"
	}
}

// FetchAccountPnL differences the cumulative series across the window.
// Lifetime reports the latest cumulative marked PnL, not a delta.
func FetchAccountPnL(ctx context.Context, api userPnLAPI, w sharps.Wallet, window time.Duration, lifetime bool) (AccountPnL, error) {
	out := AccountPnL{Name: w.Name, Window: window, Lifetime: lifetime}
	if !lifetime {
		if window < minPnLWindow {
			return out, fmt.Errorf("pnl windows start at 1h")
		}
		if window > maxPnLWindow {
			window = maxPnLWindow
			out.Window = window
		}
	}
	interval, fidelity := AccountPnLRequest(window, lifetime)
	series, err := api.FetchUserPnL(ctx, w.Address, interval, fidelity)
	if err != nil {
		return out, err
	}
	delta, from, to, partial, realizedOnly, ok := accountPnLDelta(series.Points, window, lifetime)
	if !ok {
		return out, fmt.Errorf("no pnl for that window")
	}
	out.PnL = delta
	out.From = from
	out.To = to
	out.Partial = partial
	out.RealizedOnly = realizedOnly
	return out, nil
}

// FetchMarketPnL sums open and closed total profit for one wallet across
// every option on the market's event. A one-market event is that market alone.
func FetchMarketPnL(ctx context.Context, api pnlMarketAPI, w sharps.Wallet, query string, wallets []sharps.Wallet) (MarketPnL, error) {
	query = strings.TrimSpace(query)
	out := MarketPnL{Name: w.Name, Query: query}
	if query == "" {
		return out, fmt.Errorf("market required")
	}
	resolved, err := resolvePnLMarket(ctx, api, query, wallets)
	if err != nil {
		return out, err
	}
	out.Title = resolved.title
	out.Slug = resolved.slug
	out.URL = resolved.url
	if resolved.cid == "" {
		return out, fmt.Errorf("market %q has no condition id", query)
	}
	cids := []string{resolved.cid}
	if slug := strings.TrimSpace(resolved.eventSlug); slug != "" {
		if listing, err := api.FetchEventListing(ctx, slug); err == nil {
			if ids := eventConditionIDs(listing.Markets, resolved.cid); len(ids) > 0 {
				cids = ids
			}
			if len(cids) > 1 {
				if t := strings.TrimSpace(listing.Title); t != "" {
					out.Title = t
				}
			}
		}
	}
	rows, err := fetchConditionPnL(ctx, api, w.Address, cids)
	if err != nil {
		return out, err
	}
	want := conditionSet(cids)
	for _, row := range rows {
		id := strings.TrimSpace(row.ConditionID)
		if id == "" {
			if len(cids) != 1 {
				continue
			}
		} else if _, ok := want[strings.ToLower(id)]; !ok {
			continue
		}
		out.HasPosition = true
		out.PnL += row.LegPnL()
	}
	return out, nil
}

type resolvedPnLMarket struct {
	title, slug, url, cid, eventSlug string
}

func resolvePnLMarket(ctx context.Context, api pnlMarketAPI, query string, wallets []sharps.Wallet) (resolvedPnLMarket, error) {
	if polymarket.IsExplicitMarketRef(query) {
		m, err := api.ResolveMarket(ctx, query)
		if err != nil {
			return resolvedPnLMarket{}, err
		}
		title := strings.TrimSpace(m.Question)
		if title == "" {
			title = strings.TrimSpace(m.Slug)
		}
		return resolvedPnLMarket{
			title: title, slug: m.Slug, url: m.URL,
			cid: strings.TrimSpace(m.ConditionID), eventSlug: m.EventSlug,
		}, nil
	}
	hit, err := resolvePosMarket(ctx, api, query, wallets)
	if err != nil {
		return resolvedPnLMarket{}, err
	}
	title := strings.TrimSpace(hit.Market.Question)
	if title == "" {
		title = strings.TrimSpace(hit.GroupItemTitle)
	}
	if title == "" {
		title = strings.TrimSpace(hit.Market.Slug)
	}
	return resolvedPnLMarket{
		title: title, slug: hit.Market.Slug, url: hit.Market.URL,
		cid: strings.TrimSpace(hit.Market.ConditionID), eventSlug: hit.Market.EventSlug,
	}, nil
}

func eventConditionIDs(markets []polymarket.Market, extra string) []string {
	var out []string
	seen := make(map[string]struct{}, len(markets)+1)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		key := strings.ToLower(id)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, id)
	}
	for _, m := range markets {
		add(m.ConditionID)
	}
	add(extra)
	return out
}

func conditionSet(ids []string) map[string]struct{} {
	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" {
			continue
		}
		out[id] = struct{}{}
	}
	return out
}

func fetchConditionPnL(ctx context.Context, api positionLookup, user string, cids []string) ([]polymarket.Position, error) {
	market := strings.Join(cids, ",")
	var all []polymarket.Position
	for _, status := range []string{"OPEN", "CLOSED"} {
		rows, err := fetchPositionStatus(ctx, api, user, market, status)
		if err != nil {
			return all, err
		}
		all = append(all, rows...)
	}
	return all, nil
}

func fetchPositionStatus(ctx context.Context, api positionLookup, user, cid, status string) ([]polymarket.Position, error) {
	cursor := ""
	var all []polymarket.Position
	for page := 0; page < 5; page++ {
		var next string
		rows, err := api.FetchPositions(ctx, polymarket.FetchPositionsOptions{
			User:       user,
			Market:     cid,
			Status:     status,
			Limit:      500,
			Cursor:     cursor,
			NextCursor: &next,
		})
		if err != nil {
			return all, err
		}
		all = append(all, rows...)
		if len(rows) == 0 || next == "" || next == cursor {
			return all, nil
		}
		cursor = next
	}
	return all, nil
}

// accountPnLDelta subtracts the cumulative point at the start of the window
// from the latest point. Lifetime returns the latest cumulative value.
func accountPnLDelta(points []polymarket.UserPnLPoint, window time.Duration, lifetime bool) (delta float64, from, to int64, partial, realizedOnly, ok bool) {
	realizedOnly = !seriesHas(points, false)
	if realizedOnly && !seriesHas(points, true) {
		return 0, 0, 0, false, false, false
	}
	type sample struct {
		ts int64
		v  float64
	}
	var pts []sample
	for _, p := range points {
		v, has := pointPnL(p, realizedOnly)
		if !has {
			continue
		}
		pts = append(pts, sample{ts: p.Timestamp, v: v})
	}
	if len(pts) == 0 {
		return 0, 0, 0, false, realizedOnly, false
	}
	latest := pts[0]
	oldest := pts[0]
	for _, p := range pts[1:] {
		if p.ts >= latest.ts {
			latest = p
		}
		if p.ts <= oldest.ts {
			oldest = p
		}
	}
	if lifetime {
		return latest.v, oldest.ts, latest.ts, false, realizedOnly, true
	}
	target := latest.ts - int64(window/time.Second)
	base := oldest
	found := false
	for _, p := range pts {
		if p.ts <= target && (!found || p.ts >= base.ts) {
			base = p
			found = true
		}
	}
	if !found {
		partial = true
		base = oldest
	}
	if base.ts == latest.ts {
		return 0, 0, 0, false, realizedOnly, false
	}
	return latest.v - base.v, base.ts, latest.ts, partial, realizedOnly, true
}

func seriesHas(points []polymarket.UserPnLPoint, realized bool) bool {
	for _, p := range points {
		if _, ok := pointPnL(p, realized); ok {
			return true
		}
	}
	return false
}

func pointPnL(p polymarket.UserPnLPoint, realized bool) (float64, bool) {
	if realized {
		if p.RealizedPnL == nil {
			return 0, false
		}
		return *p.RealizedPnL, true
	}
	if p.PositionPnL == nil {
		return 0, false
	}
	return *p.PositionPnL, true
}

// FormatAccountPnL is the Telegram body for an account window.
func FormatAccountPnL(r AccountPnL) string {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = "Wallet"
	}
	label := "All"
	if !r.Lifetime {
		label = FormatChartWindow(r.Window)
		if r.Partial && r.To > r.From {
			covered := time.Duration(r.To-r.From) * time.Second
			label = fmt.Sprintf("%s (from %s)", FormatChartWindow(r.Window), FormatChartWindow(covered))
		}
	}
	if r.RealizedOnly {
		label += " realized"
	}
	return name + "\n" + label + "  " + formatCashUSD(r.PnL)
}

// FormatMarketPnL is the Telegram body for account profit on one market.
func FormatMarketPnL(r MarketPnL) string {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = "Wallet"
	}
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(r.Slug)
	}
	if title == "" {
		title = strings.TrimSpace(r.Query)
	}
	if title == "" {
		title = "Market"
	}
	if !r.HasPosition {
		return title + "\n" + name + "\nNo position on that market."
	}
	return title + "\n" + name + "\nTotal  " + formatCashUSD(r.PnL)
}

// TraderFromReply reads the single trader a replied-to message is about.
// Fills, /cash, /netvalue, /port, and a one-trader /net qualify. A message about several
// traders does not.
func TraderFromReply(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	if name, ok := traderFromMarketPnL(text); ok {
		return name, true
	}
	if name, ok := traderFromAccountPnL(text); ok {
		return name, true
	}
	if name, ok := traderFromFill(text); ok {
		return name, true
	}
	if name, ok := traderFromCash(text); ok {
		return name, true
	}
	if name, ok := traderFromNetValue(text); ok {
		return name, true
	}
	return traderFromBook(text)
}

func traderFromMarketPnL(text string) (string, bool) {
	var content []string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || isNote(ln) {
			continue
		}
		content = append(content, ln)
	}
	for i, ln := range content {
		if !strings.HasPrefix(ln, "Total  ") && ln != "No position on that market." {
			continue
		}
		if i < 1 {
			return "", false
		}
		name := content[i-1]
		if name == "" || isStatus(name) || strings.HasPrefix(name, "/") {
			return "", false
		}
		return name, true
	}
	return "", false
}

func traderFromAccountPnL(text string) (string, bool) {
	var content []string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || isNote(ln) {
			continue
		}
		content = append(content, ln)
	}
	if len(content) != 2 || !looksLikeAccountPnLLine(content[1]) {
		return "", false
	}
	name := content[0]
	if name == "" || isStatus(name) || isFillLine(name) || strings.HasPrefix(name, "/") {
		return "", false
	}
	return name, true
}

func looksLikeAccountPnLLine(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "$") || strings.HasPrefix(s, "Total") || strings.HasPrefix(s, "Cash ") {
		return false
	}
	field := strings.Fields(s)
	if len(field) == 0 {
		return false
	}
	if field[0] == "All" {
		return true
	}
	_, ok := parsePnLWindow(field[0])
	return ok
}

func traderFromFill(text string) (string, bool) {
	var first string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || isNote(ln) {
			continue
		}
		first = ln
		break
	}
	if !isFillLine(first) {
		return "", false
	}
	fields := strings.Fields(first)
	at := -1
	for i, f := range fields {
		if f == "@" {
			at = i
			break
		}
	}
	if at < 3 {
		return "", false
	}
	name := strings.TrimSpace(strings.Join(fields[:at-3], " "))
	if name == "" || strings.HasPrefix(name, "/") {
		return "", false
	}
	return name, true
}

func traderFromCash(text string) (string, bool) {
	var content []string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || isNote(ln) {
			continue
		}
		content = append(content, ln)
	}
	if len(content) < 2 || !strings.HasPrefix(content[1], "Cash ") {
		return "", false
	}
	name := content[0]
	if name == "" || isStatus(name) || strings.HasPrefix(name, "/") {
		return "", false
	}
	return name, true
}

func traderFromNetValue(text string) (string, bool) {
	var content []string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || isNote(ln) {
			continue
		}
		content = append(content, ln)
	}
	if len(content) < 4 || !strings.HasPrefix(content[1], "Market ") || !strings.HasPrefix(content[2], "Cash ") || !strings.HasPrefix(content[3], "Net ") {
		return "", false
	}
	name := content[0]
	if name == "" || isStatus(name) || strings.HasPrefix(name, "/") {
		return "", false
	}
	return name, true
}

func traderFromBook(text string) (string, bool) {
	var blocks [][]string
	var block []string
	flush := func() {
		if len(block) > 0 {
			blocks = append(blocks, block)
		}
		block = nil
	}
	for _, ln := range strings.Split(text, "\n") {
		if strings.TrimSpace(ln) == "" {
			flush()
			continue
		}
		block = append(block, strings.TrimSpace(ln))
	}
	flush()

	var names []string
	pending := ""
	for _, b := range blocks {
		if name, ok := bookTrader(b); ok {
			names = appendUnique(names, name)
			pending = ""
			continue
		}
		lines := withoutNotes(b)
		if pending != "" && holdingsBlock(lines) {
			names = appendUnique(names, pending)
			pending = ""
			continue
		}
		pending = ""
		if len(lines) == 1 && !strings.EqualFold(lines[0], "All tracked") && !isStatus(lines[0]) && !isFillLine(lines[0]) {
			if _, market := netOrPortTitle(lines[0]); !market {
				pending = lines[0]
			}
		}
	}
	if len(names) != 1 {
		return "", false
	}
	return names[0], true
}

func withoutNotes(lines []string) []string {
	var out []string
	for _, ln := range lines {
		if isNote(ln) {
			continue
		}
		out = append(out, ln)
	}
	return out
}

func holdingsBlock(lines []string) bool {
	for _, ln := range lines {
		if _, ok := netOrPortTitle(ln); ok {
			return true
		}
		if strings.HasPrefix(ln, "No open non-sports") {
			return true
		}
	}
	return false
}

func bookTrader(lines []string) (string, bool) {
	if len(lines) == 0 {
		return "", false
	}
	head := lines[0]
	if head == "" || isFillLine(head) || isStatus(head) || isNote(head) || strings.HasPrefix(head, "/") {
		return "", false
	}
	if _, ok := netOrPortTitle(head); ok {
		return "", false
	}
	saw := false
	for _, ln := range lines[1:] {
		if _, ok := netOrPortTitle(ln); ok {
			saw = true
		}
		if strings.HasPrefix(ln, "No open non-sports") {
			saw = true
		}
	}
	if !saw {
		return "", false
	}
	return head, true
}
