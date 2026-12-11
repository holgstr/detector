package alert

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

const muteUsage = "Usage: /mute <market> — hides buy and sell alerts for every option on that event (words, slug, or URL). /muted lists them. /unmute turns one back on."

const muteWordUsage = "Usage: /muteword <word> — hides buy and sell alerts when the market name contains that word. /muteword lists them. /unmuteword turns one back on."

type eventListingAPI interface {
	FetchEventListing(ctx context.Context, eventSlug string) (polymarket.EventListing, error)
}

// MutedEvent is one event whose buy and sell alerts stay off.
// EventSlug covers options added later. Condition ids and market slugs
// cover fills that arrive without an event slug.
type MutedEvent struct {
	Title        string   `json:"title"`
	EventSlug    string   `json:"event_slug,omitempty"`
	ConditionIDs []string `json:"condition_ids,omitempty"`
	Slugs        []string `json:"slugs,omitempty"`
}

// ResolveMute finds every option on the event behind a market query.
func ResolveMute(ctx context.Context, api interface {
	posMarketAPI
	positionLookup
	eventListingAPI
}, query string, wallets []sharps.Wallet) (MutedEvent, string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return MutedEvent{}, muteUsage
	}
	hit, err := resolvePosMarket(ctx, api, query, wallets)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "resolved") {
			return MutedEvent{}, fmt.Sprintf("%q is resolved, not an active market.", query)
		}
		if strings.Contains(low, "active market") || strings.Contains(low, "no active") {
			return MutedEvent{}, fmt.Sprintf("No active market matching %q.", query)
		}
		return MutedEvent{}, fmt.Sprintf("Couldn't load market: %v", err)
	}
	var listing polymarket.EventListing
	if slug := strings.TrimSpace(hit.Market.EventSlug); slug != "" {
		got, listErr := api.FetchEventListing(ctx, slug)
		if listErr == nil {
			listing = got
		}
	}
	return muteFromMarket(hit, listing), ""
}

func muteFromMarket(hit polymarket.SearchMarket, listing polymarket.EventListing) MutedEvent {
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
	eventSlug := strings.TrimSpace(hit.Market.EventSlug)
	if listing.Slug != "" {
		eventSlug = strings.TrimSpace(listing.Slug)
	}
	ids := map[string]struct{}{}
	slugs := map[string]struct{}{}
	add := func(id, slug string) {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			ids[id] = struct{}{}
		}
		if slug = strings.ToLower(strings.TrimSpace(slug)); slug != "" {
			slugs[slug] = struct{}{}
		}
	}
	add(hit.Market.ConditionID, hit.Market.Slug)
	for _, mar := range listing.Markets {
		add(mar.ConditionID, mar.Slug)
	}
	return MutedEvent{
		Title:        title,
		EventSlug:    eventSlug,
		ConditionIDs: sortedKeys(ids),
		Slugs:        sortedKeys(slugs),
	}
}

func sortedKeys(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MuteEvent records ev. A repeat of the same event refreshes its options.
// already is true when that event was muted before this call.
func (s *State) MuteEvent(ev MutedEvent) (already bool) {
	if s == nil {
		return false
	}
	ev = normalizeMute(ev)
	for i, old := range s.Muted {
		if sameMutedEvent(old, ev) {
			s.Muted[i] = mergeMute(old, ev)
			return true
		}
	}
	s.Muted = append(s.Muted, ev)
	return false
}

// UnmuteQuery drops the one muted event matching query.
// hits is how many matched; the row is removed only when hits == 1.
// An empty query removes the only muted event.
func (s *State) UnmuteQuery(query string) (MutedEvent, int) {
	if s == nil || len(s.Muted) == 0 {
		return MutedEvent{}, 0
	}
	query = strings.TrimSpace(query)
	if query == "" {
		if len(s.Muted) == 1 {
			got := s.Muted[0]
			s.Muted = nil
			return got, 1
		}
		return MutedEvent{}, len(s.Muted)
	}
	idx := muteHits(s.Muted, query)
	if len(idx) != 1 {
		return MutedEvent{}, len(idx)
	}
	got := s.Muted[idx[0]]
	s.Muted = append(s.Muted[:idx[0]], s.Muted[idx[0]+1:]...)
	if len(s.Muted) == 0 {
		s.Muted = nil
	}
	return got, 1
}

// UnmuteEvent drops the muted row for ev (same event slug or a shared option).
func (s *State) UnmuteEvent(ev MutedEvent) (MutedEvent, bool) {
	if s == nil || len(s.Muted) == 0 {
		return MutedEvent{}, false
	}
	ev = normalizeMute(ev)
	for i, old := range s.Muted {
		if sameMutedEvent(old, ev) {
			s.Muted = append(s.Muted[:i], s.Muted[i+1:]...)
			if len(s.Muted) == 0 {
				s.Muted = nil
			}
			return old, true
		}
	}
	return MutedEvent{}, false
}

// MutedActivity reports whether a fill is on a muted event.
func (s *State) MutedActivity(eventSlug, conditionID, marketSlug string) bool {
	if s == nil {
		return false
	}
	for _, ev := range s.Muted {
		if muteCovers(ev, eventSlug, conditionID, marketSlug) {
			return true
		}
	}
	return false
}

func muteCovers(ev MutedEvent, eventSlug, conditionID, marketSlug string) bool {
	if slug := strings.ToLower(strings.TrimSpace(ev.EventSlug)); slug != "" && strings.EqualFold(strings.TrimSpace(eventSlug), slug) {
		return true
	}
	id := strings.ToLower(strings.TrimSpace(conditionID))
	if id != "" {
		for _, cid := range ev.ConditionIDs {
			if cid == id {
				return true
			}
		}
	}
	ms := strings.ToLower(strings.TrimSpace(marketSlug))
	if ms != "" {
		for _, slug := range ev.Slugs {
			if slug == ms {
				return true
			}
		}
	}
	return false
}

func sameMutedEvent(a, b MutedEvent) bool {
	if slug := strings.ToLower(strings.TrimSpace(a.EventSlug)); slug != "" && strings.EqualFold(slug, b.EventSlug) {
		return true
	}
	for _, id := range a.ConditionIDs {
		for _, other := range b.ConditionIDs {
			if id == other {
				return true
			}
		}
	}
	return false
}

func mergeMute(old, ev MutedEvent) MutedEvent {
	if strings.TrimSpace(ev.Title) != "" {
		old.Title = ev.Title
	}
	if strings.TrimSpace(ev.EventSlug) != "" {
		old.EventSlug = ev.EventSlug
	}
	ids := map[string]struct{}{}
	slugs := map[string]struct{}{}
	for _, id := range append(append([]string{}, old.ConditionIDs...), ev.ConditionIDs...) {
		if id != "" {
			ids[id] = struct{}{}
		}
	}
	for _, slug := range append(append([]string{}, old.Slugs...), ev.Slugs...) {
		if slug != "" {
			slugs[slug] = struct{}{}
		}
	}
	old.ConditionIDs = sortedKeys(ids)
	old.Slugs = sortedKeys(slugs)
	return normalizeMute(old)
}

func normalizeMute(ev MutedEvent) MutedEvent {
	ev.Title = strings.TrimSpace(ev.Title)
	ev.EventSlug = strings.TrimSpace(ev.EventSlug)
	ids := map[string]struct{}{}
	slugs := map[string]struct{}{}
	for _, id := range ev.ConditionIDs {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			ids[id] = struct{}{}
		}
	}
	for _, slug := range ev.Slugs {
		if slug = strings.ToLower(strings.TrimSpace(slug)); slug != "" {
			slugs[slug] = struct{}{}
		}
	}
	ev.ConditionIDs = sortedKeys(ids)
	ev.Slugs = sortedKeys(slugs)
	if ev.Title == "" {
		ev.Title = ev.EventSlug
	}
	if ev.Title == "" {
		ev.Title = "that event"
	}
	return ev
}

func muteHits(rows []MutedEvent, query string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	var hits []int
	for i, ev := range rows {
		if muteQueryMatch(ev, q) {
			hits = append(hits, i)
		}
	}
	return hits
}

func muteQueryMatch(ev MutedEvent, q string) bool {
	if q == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(ev.EventSlug), q) {
		return true
	}
	for _, id := range ev.ConditionIDs {
		if id == q {
			return true
		}
	}
	for _, slug := range ev.Slugs {
		if slug == q {
			return true
		}
	}
	title := strings.ToLower(strings.TrimSpace(ev.Title))
	if title == q || strings.Contains(title, q) {
		return true
	}
	toks := strings.Fields(q)
	if len(toks) == 0 {
		return false
	}
	hay := title + " " + strings.ToLower(ev.EventSlug)
	for _, t := range toks {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

// AddMuteWord records a market-name keyword. already is true when that
// word was already muted. A word shorter than 2 characters is rejected.
func (s *State) AddMuteWord(raw string) (word string, already bool, errMsg string) {
	word = canonicalMuteWord(raw)
	if len([]rune(word)) < 2 {
		return "", false, muteWordUsage
	}
	if s == nil {
		return word, false, ""
	}
	for _, old := range s.MuteWords {
		if old == word {
			return word, true, ""
		}
	}
	s.MuteWords = append(s.MuteWords, word)
	return word, false, ""
}

// RemoveMuteWord drops one muted keyword.
// hits is how many matched; the word is removed only when hits == 1.
// An empty query removes the only muted word.
func (s *State) RemoveMuteWord(raw string) (string, int) {
	if s == nil || len(s.MuteWords) == 0 {
		return "", 0
	}
	q := canonicalMuteWord(raw)
	if q == "" {
		if len(s.MuteWords) == 1 {
			got := s.MuteWords[0]
			s.MuteWords = nil
			return got, 1
		}
		return "", len(s.MuteWords)
	}
	idx := muteWordHits(s.MuteWords, q)
	if len(idx) != 1 {
		return "", len(idx)
	}
	got := s.MuteWords[idx[0]]
	s.MuteWords = append(s.MuteWords[:idx[0]], s.MuteWords[idx[0]+1:]...)
	if len(s.MuteWords) == 0 {
		s.MuteWords = nil
	}
	return got, 1
}

// MutedByWord reports whether the market name shown on a fill contains a
// muted keyword. Title is the name; slug is used when the title is empty.
func (s *State) MutedByWord(title, slug string) bool {
	if s == nil || len(s.MuteWords) == 0 {
		return false
	}
	name := strings.TrimSpace(title)
	if name == "" {
		name = strings.TrimSpace(slug)
	}
	if name == "" {
		return false
	}
	low := strings.ToLower(name)
	for _, w := range s.MuteWords {
		if w != "" && strings.Contains(low, w) {
			return true
		}
	}
	return false
}

func canonicalMuteWord(raw string) string {
	q := strings.TrimSpace(raw)
	if n := len(q); n >= 2 {
		if (q[0] == '"' && q[n-1] == '"') || (q[0] == '\'' && q[n-1] == '\'') {
			q = strings.TrimSpace(q[1 : n-1])
		}
	}
	return strings.ToLower(strings.Join(strings.Fields(q), " "))
}

func muteWordHits(words []string, q string) []int {
	var exact []int
	var partial []int
	for i, w := range words {
		if w == q {
			exact = append(exact, i)
			continue
		}
		if strings.Contains(w, q) {
			partial = append(partial, i)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

// FormatMuteWordList is /muteword with no word.
func FormatMuteWordList(words []string) string {
	rows := append([]string(nil), words...)
	if len(rows) == 0 {
		return "No muted words."
	}
	sort.Strings(rows)
	var b strings.Builder
	b.WriteString("Muted words:")
	for _, w := range rows {
		b.WriteByte('\n')
		b.WriteString(w)
	}
	return b.String()
}

// FormatMuteOverview is /mute with no market: events, then keywords.
func FormatMuteOverview(events []MutedEvent, words []string) string {
	if len(events) == 0 && len(words) == 0 {
		return "No muted events."
	}
	if len(words) == 0 {
		return FormatMuteList(events)
	}
	if len(events) == 0 {
		return FormatMuteWordList(words)
	}
	return FormatMuteList(events) + "\n\n" + FormatMuteWordList(words)
}

// FormatMutedWord confirms a keyword mute.
func FormatMutedWord(word string, already bool) string {
	if already {
		return fmt.Sprintf("Already muting markets whose name contains %q.", word)
	}
	return fmt.Sprintf("Muted markets whose name contains %q.\nBuy and sell alerts stay off.", word)
}

// FormatUnmutedWord confirms a keyword mute was removed.
func FormatUnmutedWord(word string) string {
	return fmt.Sprintf("Unmuted markets whose name contains %q.", word)
}

// FormatMuteList is /mute or /muted with no market.
func FormatMuteList(events []MutedEvent) string {
	if len(events) == 0 {
		return "No muted events."
	}
	rows := append([]MutedEvent(nil), events...)
	sort.Slice(rows, func(i, j int) bool {
		return strings.ToLower(rows[i].Title) < strings.ToLower(rows[j].Title)
	})
	var b strings.Builder
	b.WriteString("Muted events:")
	for _, ev := range rows {
		b.WriteByte('\n')
		b.WriteString(muteTitle(ev))
	}
	return b.String()
}

// FormatMuted confirms a new mute.
func FormatMuted(ev MutedEvent, already bool) string {
	title := muteTitle(ev)
	if already {
		return fmt.Sprintf("Already muted %s.", title)
	}
	return fmt.Sprintf("Muted %s.\nBuy and sell alerts stay off for every option.", title)
}

// FormatUnmuted confirms a mute was removed.
func FormatUnmuted(ev MutedEvent) string {
	return fmt.Sprintf("Unmuted %s.", muteTitle(ev))
}

func muteTitle(ev MutedEvent) string {
	title := strings.TrimSpace(ev.Title)
	if title == "" {
		title = strings.TrimSpace(ev.EventSlug)
	}
	if title == "" {
		title = "that event"
	}
	return title
}
