// Package venuequery turns a Polymarket-style question into the few words
// Kalshi and Pascal use for the same main market.
//
// "Will the Republicans win the Nevada governor race" is the Nevada governor
// winner, Republican side. The venues title that "Nevada Governor winner?"
// and name the side "Joe Lombardo" or "Republicans", so a match that insists
// on every word in the question misses it.
package venuequery

import (
	"strings"
	"unicode"
)

// SubjectQuery turns a Polymarket URL into the event name other venues can
// search ("south carolina senate 2026"). Words the user typed are unchanged.
func SubjectQuery(query string) string {
	q := strings.TrimSpace(query)
	low := strings.ToLower(q)
	const host = "polymarket.com/"
	idx := strings.Index(low, host)
	if idx < 0 {
		return q
	}
	rest := q[idx+len(host):]
	if cut := strings.IndexAny(rest, "?#"); cut >= 0 {
		rest = rest[:cut]
	}
	rest = strings.Trim(rest, "/")
	var slug string
	for _, part := range strings.Split(rest, "/") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch strings.ToLower(part) {
		case "event", "events", "market", "markets", "sports":
			continue
		}
		slug = part
		break
	}
	if slug == "" {
		return q
	}
	slug = strings.ReplaceAll(slug, "-", " ")
	slug = strings.ReplaceAll(slug, "_", " ")
	return strings.TrimSpace(slug)
}

// SearchQuery is the text to send to a venue search API: the subject, without
// question boilerplate or a party name. Party words are kept for local
// matching (MatchTokens) but dropped here because Pascal's search misses the
// event when the party is not part of the event title.
func SearchQuery(query string) string {
	query = SubjectQuery(query)
	kept := withoutParty(MatchTokens(query))
	if len(kept) == 0 {
		kept = MatchTokens(query)
	}
	if len(kept) == 0 {
		return strings.TrimSpace(query)
	}
	return strings.Join(kept, " ")
}

// MatchTokens is the query with question boilerplate and years removed.
// "Will the Republicans win the Nevada governor race in 2026" becomes
// republicans, nevada, governor. If that drops everything, the raw tokens
// are returned.
func MatchTokens(query string) []string {
	raw := Tokens(query)
	kept := make([]string, 0, len(raw))
	for _, t := range raw {
		if stopword(t) || isYear(t) {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == 0 {
		return raw
	}
	return kept
}

// Tokens splits query into lowercase words.
func Tokens(query string) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(query) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		b.WriteByte(' ')
	}
	return strings.Fields(b.String())
}

// ContainsAll reports whether every token appears in hay, allowing a party
// or office stem (republicans → republican, governorship → governor).
func ContainsAll(hay string, toks []string) bool {
	hay = strings.ToLower(hay)
	if len(toks) == 0 {
		return false
	}
	for _, t := range toks {
		if !tokenIn(hay, t) {
			return false
		}
	}
	return true
}

// PartyHint is "republican" or "democrat" when symbol's last segment is a
// party code (GOVPARTYNV-26-R, NV_GOV_2026.REP). Candidate names on Kalshi
// do not say the party; the ticker does.
func PartyHint(symbol string) string {
	switch lastSegment(strings.ToLower(strings.TrimSpace(symbol))) {
	case "r", "rep", "gop":
		return "republican"
	case "d", "dem":
		return "democrat"
	default:
		return ""
	}
}

// EventPenalty counts content words in an event title the query did not ask
// for. "Nevada Governor winner?" is 0 for "nevada governor"; "Nevada Governor
// margin of victory" is 2. Generic words (winner, next, the, of) are ignored,
// and a place or office stem counts as asked (france covers french).
func EventPenalty(eventTitle, query string) int {
	asked := make(map[string]struct{})
	for _, t := range MatchTokens(query) {
		asked[t] = struct{}{}
		if f := fold(t); f != t {
			asked[f] = struct{}{}
		}
	}
	seen := make(map[string]struct{})
	n := 0
	for _, w := range Tokens(eventTitle) {
		if stopword(w) || isYear(w) || genericTitleWord(w) {
			continue
		}
		fw := fold(w)
		if _, ok := asked[w]; ok {
			continue
		}
		if _, ok := asked[fw]; ok {
			continue
		}
		if _, dup := seen[fw]; dup {
			continue
		}
		seen[fw] = struct{}{}
		n++
	}
	return n
}

// TitleQuery rewrites a noun query into the words Polymarket uses in event
// titles. "president france" becomes "presidential french". Empty when the
// query is already in that form.
func TitleQuery(query string) string {
	toks := Tokens(query)
	out := make([]string, 0, len(toks))
	changed := false
	for _, t := range toks {
		if stopword(t) {
			continue
		}
		form := titleForm(t)
		if form != t {
			changed = true
		}
		out = append(out, form)
	}
	if !changed || len(out) == 0 {
		return ""
	}
	rewritten := strings.Join(out, " ")
	if strings.EqualFold(rewritten, strings.TrimSpace(query)) {
		return ""
	}
	return rewritten
}

// Fold canonicalizes a party, place, or office token so "french" and "france"
// compare equal. Unknown tokens are returned unchanged.
func Fold(tok string) string {
	return fold(tok)
}

func withoutParty(toks []string) []string {
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		switch fold(t) {
		case "republican", "democrat":
			continue
		}
		out = append(out, t)
	}
	return out
}

func tokenIn(hay, tok string) bool {
	if tok == "" {
		return false
	}
	if strings.Contains(hay, tok) {
		return true
	}
	canon := fold(tok)
	if canon != tok && strings.Contains(hay, canon) {
		return true
	}
	for _, w := range Tokens(hay) {
		if fold(w) == canon {
			return true
		}
	}
	return false
}

func fold(tok string) string {
	switch tok {
	case "gop", "republican", "republicans":
		return "republican"
	case "dem", "dems", "democrat", "democrats", "democratic":
		return "democrat"
	case "governor", "governors", "governorship", "gubernatorial":
		return "governor"
	case "president", "presidential", "presidency":
		return "president"
	case "senate", "senator", "senators", "senatorial":
		return "senate"
	case "mayor", "mayoral":
		return "mayor"
	case "france", "french":
		return "france"
	case "germany", "german":
		return "germany"
	case "italy", "italian":
		return "italy"
	case "spain", "spanish":
		return "spain"
	case "sweden", "swedish":
		return "sweden"
	case "norway", "norwegian":
		return "norway"
	case "poland", "polish":
		return "poland"
	case "turkey", "turkish":
		return "turkey"
	case "greece", "greek":
		return "greece"
	case "ireland", "irish":
		return "ireland"
	case "scotland", "scottish":
		return "scotland"
	case "portugal", "portuguese":
		return "portugal"
	case "netherlands", "holland", "dutch":
		return "netherlands"
	case "brazil", "brazilian":
		return "brazil"
	case "mexico", "mexican":
		return "mexico"
	case "canada", "canadian":
		return "canada"
	case "australia", "australian":
		return "australia"
	case "japan", "japanese":
		return "japan"
	case "china", "chinese":
		return "china"
	case "russia", "russian":
		return "russia"
	case "ukraine", "ukrainian":
		return "ukraine"
	case "israel", "israeli":
		return "israel"
	case "india", "indian":
		return "india"
	case "korea", "korean":
		return "korea"
	case "argentina", "argentine", "argentinian":
		return "argentina"
	case "britain", "british", "uk":
		return "britain"
	default:
		return tok
	}
}

// titleForm is the spelling Polymarket puts in an event title.
func titleForm(tok string) string {
	switch tok {
	case "france":
		return "french"
	case "germany":
		return "german"
	case "italy":
		return "italian"
	case "spain":
		return "spanish"
	case "sweden":
		return "swedish"
	case "norway":
		return "norwegian"
	case "poland":
		return "polish"
	case "turkey":
		return "turkish"
	case "greece":
		return "greek"
	case "ireland":
		return "irish"
	case "scotland":
		return "scottish"
	case "portugal":
		return "portuguese"
	case "netherlands", "holland":
		return "dutch"
	case "brazil":
		return "brazilian"
	case "mexico":
		return "mexican"
	case "canada":
		return "canadian"
	case "australia":
		return "australian"
	case "japan":
		return "japanese"
	case "china":
		return "chinese"
	case "russia":
		return "russian"
	case "ukraine":
		return "ukrainian"
	case "israel":
		return "israeli"
	case "india":
		return "indian"
	case "korea":
		return "korean"
	case "argentina", "argentine":
		return "argentinian"
	case "britain", "uk":
		return "british"
	case "president", "presidency":
		return "presidential"
	case "gubernatorial":
		return "governor"
	case "senatorial", "senator", "senators":
		return "senate"
	case "mayoral":
		return "mayor"
	default:
		return tok
	}
}

func genericTitleWord(w string) bool {
	switch w {
	case "winner", "winners", "next", "upcoming":
		return true
	default:
		return false
	}
}

func lastSegment(s string) string {
	cut := -1
	for i, r := range s {
		if r == '-' || r == '.' || r == '_' {
			cut = i
		}
	}
	if cut < 0 || cut+1 >= len(s) {
		return s
	}
	return s[cut+1:]
}

func isYear(t string) bool {
	if len(t) != 4 || (!strings.HasPrefix(t, "19") && !strings.HasPrefix(t, "20")) {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func stopword(t string) bool {
	switch t {
	case "a", "an", "the", "of", "to", "be", "in", "on", "for", "by", "and", "or",
		"will", "would", "can", "may",
		"who", "what", "when", "which",
		"do", "does", "did", "is", "are", "was", "were",
		"win", "wins", "winning", "winner", "winners",
		"race", "races",
		"election", "elections",
		"party",
		"this", "that", "these", "those",
		"from", "with", "at", "into", "about", "over", "under",
		"it", "its", "their",
		"yes", "no":
		return true
	default:
		return false
	}
}
