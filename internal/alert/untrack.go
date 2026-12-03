package alert

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

const untrackUsage = "Usage: /untrack <market> — stops every price watch and price alert on that event (every option; words, slug, or URL)."

// UntrackTarget is one event's options, resolved from a single market name.
type UntrackTarget struct {
	Title string
	match eventMatch
}

type eventMatch struct {
	eventSlug string
	ids       map[string]struct{}
	slugs     map[string]struct{}
}

type eventListingAPI interface {
	FetchEventListing(ctx context.Context, eventSlug string) (polymarket.EventListing, error)
}

// ResolveUntrack finds the event behind a market query. Naming one option
// is enough: every market on that event is included, including resolved ones.
func ResolveUntrack(ctx context.Context, api interface {
	posMarketAPI
	positionLookup
	eventListingAPI
}, query string, wallets []sharps.Wallet) (UntrackTarget, string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return UntrackTarget{}, untrackUsage
	}
	hit, err := resolvePosMarket(ctx, api, query, wallets)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "resolved") {
			return UntrackTarget{}, fmt.Sprintf("%q is resolved, not an active market.", query)
		}
		if strings.Contains(low, "active market") || strings.Contains(low, "no active") {
			return UntrackTarget{}, fmt.Sprintf("No active market matching %q.", query)
		}
		return UntrackTarget{}, fmt.Sprintf("Couldn't load market: %v", err)
	}
	var listing polymarket.EventListing
	if slug := strings.TrimSpace(hit.Market.EventSlug); slug != "" {
		got, listErr := api.FetchEventListing(ctx, slug)
		if listErr == nil {
			listing = got
		}
	}
	return untrackTarget(hit, listing), ""
}

func untrackTarget(hit polymarket.SearchMarket, listing polymarket.EventListing) UntrackTarget {
	title := strings.TrimSpace(listing.Title)
	if title == "" {
		title = strings.TrimSpace(hit.EventTitle)
	}
	if title == "" {
		title = strings.TrimSpace(hit.Market.Question)
	}
	if title == "" {
		title = strings.TrimSpace(hit.GroupItemTitle)
	}
	if title == "" {
		title = strings.TrimSpace(hit.Market.Slug)
	}
	if title == "" {
		title = "that event"
	}
	return UntrackTarget{Title: title, match: eventMatchFrom(hit, listing)}
}

func eventMatchFrom(hit polymarket.SearchMarket, listing polymarket.EventListing) eventMatch {
	m := eventMatch{
		eventSlug: strings.ToLower(strings.TrimSpace(hit.Market.EventSlug)),
		ids:       map[string]struct{}{},
		slugs:     map[string]struct{}{},
	}
	if slug := strings.ToLower(strings.TrimSpace(listing.Slug)); slug != "" {
		m.eventSlug = slug
	}
	add := func(id, slug string) {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			m.ids[id] = struct{}{}
		}
		if slug = strings.ToLower(strings.TrimSpace(slug)); slug != "" {
			m.slugs[slug] = struct{}{}
		}
	}
	add(hit.Market.ConditionID, hit.Market.Slug)
	for _, mar := range listing.Markets {
		add(mar.ConditionID, mar.Slug)
	}
	return m
}

func (m eventMatch) matches(conditionID, slug, rawURL string) bool {
	if id := strings.ToLower(strings.TrimSpace(conditionID)); id != "" {
		if _, ok := m.ids[id]; ok {
			return true
		}
	}
	if s := strings.ToLower(strings.TrimSpace(slug)); s != "" {
		if _, ok := m.slugs[s]; ok {
			return true
		}
	}
	return m.eventSlug != "" && urlEventSlug(rawURL) == m.eventSlug
}

func urlEventSlug(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		if strings.EqualFold(p, "event") && i+1 < len(parts) {
			return strings.ToLower(parts[i+1])
		}
	}
	return ""
}

// UntrackRemoval is how many live rows /untrack dropped.
type UntrackRemoval struct {
	Alerts  int
	Watches int
}

// RemoveEventTracking drops every price alert and price watch on the event.
// Both Yes and No watches on an option go, and so does every sibling option.
func (s *State) RemoveEventTracking(t UntrackTarget) UntrackRemoval {
	if s == nil {
		return UntrackRemoval{}
	}
	alerts, nAlerts := filterPriceAlerts(s.PriceAlerts, t.match)
	watches, nWatches := filterPriceWatches(s.PriceWatches, t.match)
	if nAlerts > 0 {
		s.PriceAlerts = alerts
	}
	if nWatches > 0 {
		s.PriceWatches = watches
	}
	return UntrackRemoval{Alerts: nAlerts, Watches: nWatches}
}

func filterPriceAlerts(rows []PriceAlert, m eventMatch) ([]PriceAlert, int) {
	if len(rows) == 0 {
		return rows, 0
	}
	kept := make([]PriceAlert, 0, len(rows))
	n := 0
	for _, a := range rows {
		if m.matches(a.ConditionID, a.Slug, a.URL) {
			n++
			continue
		}
		kept = append(kept, a)
	}
	if n > 0 && len(kept) == 0 {
		return nil, n
	}
	return kept, n
}

func filterPriceWatches(rows []PriceWatch, m eventMatch) ([]PriceWatch, int) {
	if len(rows) == 0 {
		return rows, 0
	}
	kept := make([]PriceWatch, 0, len(rows))
	n := 0
	for _, w := range rows {
		if m.matches(w.ConditionID, w.Slug, w.URL) {
			n++
			continue
		}
		kept = append(kept, w)
	}
	if n > 0 && len(kept) == 0 {
		return nil, n
	}
	return kept, n
}

// FormatUntrack is the Telegram reply after /untrack.
func FormatUntrack(title string, removed UntrackRemoval, alertsLeft, watchesLeft int) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "that event"
	}
	if removed.Alerts == 0 && removed.Watches == 0 {
		return fmt.Sprintf("Nothing tracked on %s.", title)
	}
	msg := fmt.Sprintf("Stopped %s on %s.", joinAnd(untrackParts(removed.Watches, removed.Alerts, "price watch", "price watches", "price alert", "price alerts")), title)
	if left := joinAnd(untrackParts(watchesLeft, alertsLeft, "watch", "watches", "alert", "alerts")); left != "" {
		msg += " " + left + " left."
	}
	return msg
}

func untrackParts(watches, alerts int, watchOne, watchMany, alertOne, alertMany string) []string {
	var parts []string
	if watches > 0 {
		parts = append(parts, countNoun(watches, watchOne, watchMany))
	}
	if alerts > 0 {
		parts = append(parts, countNoun(alerts, alertOne, alertMany))
	}
	return parts
}

func countNoun(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	default:
		return parts[0] + " and " + parts[1]
	}
}
