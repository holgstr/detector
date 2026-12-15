package alert

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/holgstr/detector/internal/polymarket"
	"github.com/holgstr/detector/internal/sharps"
)

// RulesReport is /rules output: one market's resolution text.
type RulesReport struct {
	Query  string
	Title  string
	Slug   string
	URL    string
	Text   string
	Source string
}

type rulesAPI interface {
	posMarketAPI
	positionLookup
	FetchMarketRules(ctx context.Context, conditionID string) (polymarket.MarketRules, error)
}

var (
	rulesAnchor = regexp.MustCompile(`(?i)<a\s+[^>]*href\s*=\s*"([^"]+)"[^>]*>(.*?)</a>`)
	rulesBreak  = regexp.MustCompile(`(?i)<\s*br\s*/?\s*>|<\s*/\s*p\s*>|<\s*p\s*>`)
	rulesTag    = regexp.MustCompile(`<[^>]+>`)
)

// FetchRulesReport resolves a market and loads its Polymarket rules.
func FetchRulesReport(ctx context.Context, api rulesAPI, query string, wallets []sharps.Wallet) (RulesReport, error) {
	query = strings.TrimSpace(query)
	rep := RulesReport{Query: query}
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
	rules, err := api.FetchMarketRules(ctx, cid)
	if err != nil {
		return rep, err
	}
	rep.Text = cleanRulesText(rules.Description)
	rep.Source = strings.TrimSpace(rules.ResolutionSource)
	return rep, nil
}

// FormatRulesReport is one or more Telegram bodies (split under the 4096 cap).
// The first line is the market name and the next line is "Rules", so a reply
// can reuse this market the same way it reuses a /volume message.
func FormatRulesReport(r RulesReport) []string {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = "Rules"
	}
	text := strings.TrimSpace(r.Text)
	var blocks []string
	if text == "" {
		blocks = append(blocks, "No rules text on this market.")
	} else {
		blocks = append(blocks, rulesBlocks(text)...)
	}
	if src := strings.TrimSpace(r.Source); src != "" && !strings.Contains(strings.ToLower(text), strings.ToLower(src)) {
		blocks = append(blocks, "Source: "+src)
	}
	prefix := title
	if title != "Rules" {
		prefix = title + "\nRules"
	}
	return chunkTelegram(prefix, blocks)
}

func cleanRulesText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = rulesAnchor.ReplaceAllString(s, "$2 ($1)")
	s = rulesBreak.ReplaceAllString(s, "\n")
	s = rulesTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	var paras []string
	for _, p := range strings.Split(s, "\n") {
		p = strings.TrimSpace(p)
		p = strings.Join(strings.Fields(p), " ")
		if p == "" {
			if len(paras) > 0 && paras[len(paras)-1] != "" {
				paras = append(paras, "")
			}
			continue
		}
		paras = append(paras, p)
	}
	for len(paras) > 0 && paras[len(paras)-1] == "" {
		paras = paras[:len(paras)-1]
	}
	return strings.Join(paras, "\n")
}

func rulesBlocks(text string) []string {
	const maxBlock = 3000
	var blocks []string
	for _, p := range strings.Split(text, "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		blocks = append(blocks, splitRulesBlock(p, maxBlock)...)
	}
	if len(blocks) == 0 {
		return []string{"No rules text on this market."}
	}
	return blocks
}

func splitRulesBlock(p string, max int) []string {
	if max < 200 {
		max = 200
	}
	if len(p) <= max {
		return []string{p}
	}
	var out []string
	for len(p) > max {
		cut := strings.LastIndex(p[:max], " ")
		if cut < max/2 {
			cut = max
		}
		out = append(out, strings.TrimSpace(p[:cut]))
		p = strings.TrimSpace(p[cut:])
	}
	if p != "" {
		out = append(out, p)
	}
	return out
}
