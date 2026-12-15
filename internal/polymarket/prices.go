package polymarket

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// PricePoint is one sampled outcome price. T is unix seconds, Price is 0–1.
type PricePoint struct {
	Time  int64
	Price float64
}

// PriceHistory is the CLOB price series for one outcome token.
type PriceHistory struct {
	Outcome string
	TokenID string
	Points  []PricePoint
}

// FetchYesPriceHistory loads sampled Yes prices (or the first outcome) between
// start and end. fidelityMin is ignored: CLOB /prices-history was removed, and
// Data API v2 picks a bucket that still has data for the window.
// The series is one price per sample, ordered oldest-first.
func (c *Client) FetchYesPriceHistory(ctx context.Context, conditionID string, start, end int64, fidelityMin int) (PriceHistory, error) {
	conditionID = strings.TrimSpace(conditionID)
	if conditionID == "" {
		return PriceHistory{}, fmt.Errorf("empty condition id")
	}
	g, err := c.fetchGammaByCondition(ctx, conditionID)
	if err != nil {
		return PriceHistory{}, err
	}
	m := toMarket(g)
	outcome, token, err := yesToken(m)
	if err != nil {
		return PriceHistory{}, err
	}
	h, err := c.FetchTokenPriceHistory(ctx, token, start, end)
	if err != nil {
		return PriceHistory{}, err
	}
	h.Outcome = outcome
	return h, nil
}

// FetchTokenPriceHistory loads one outcome token's prices from Data API v2.
// start and end are unix seconds, inclusive. Windows longer than 15 days use
// an interval preset, because an explicit start/end is rejected past that.
func (c *Client) FetchTokenPriceHistory(ctx context.Context, tokenID string, start, end int64) (PriceHistory, error) {
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return PriceHistory{}, fmt.Errorf("empty token id")
	}
	if end <= start {
		return PriceHistory{}, fmt.Errorf("empty price window")
	}
	q := priceHistoryQuery(tokenID, start, end)
	pts := make([]PricePoint, 0, 256)
	for page := 0; page < 8; page++ {
		var body struct {
			Data []struct {
				Price     float64 `json:"price"`
				Timestamp int64   `json:"timestamp"`
			} `json:"data"`
			Pagination pagination `json:"pagination"`
		}
		if err := c.getJSON(ctx, c.dataAPI()+"/v2/prices-history?"+q.Encode(), &body); err != nil {
			return PriceHistory{}, err
		}
		for _, row := range body.Data {
			if row.Timestamp < start || row.Timestamp > end {
				continue
			}
			if row.Price < 0 || row.Price > 1 {
				continue
			}
			pts = append(pts, PricePoint{Time: row.Timestamp, Price: row.Price})
		}
		next := body.Pagination.next()
		if next == "" || !body.Pagination.HasMore {
			break
		}
		q.Set("cursor", next)
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].Time == pts[j].Time {
			return pts[i].Price < pts[j].Price
		}
		return pts[i].Time < pts[j].Time
	})
	return PriceHistory{TokenID: tokenID, Points: pts}, nil
}

// priceHistoryQuery builds a Data API v2 window.
// start/end is capped at 15 days. Up to 30 days uses interval=1m.
// Longer charts use interval=max at 3-hour buckets, which are kept indefinitely,
// and the caller drops points outside [start, end].
func priceHistoryQuery(tokenID string, start, end int64) url.Values {
	q := url.Values{}
	q.Set("token_id", tokenID)
	const day = int64(24 * 60 * 60)
	span := end - start
	switch {
	case span <= 15*day:
		q.Set("start", strconv.FormatInt(start, 10))
		// end is exclusive on v2; +1 keeps a sample timestamped at end.
		q.Set("end", strconv.FormatInt(end+1, 10))
	case span <= 30*day:
		q.Set("interval", "1m")
	default:
		q.Set("interval", "max")
		q.Set("bucket_seconds", "10800")
	}
	return q
}

func yesToken(m Market) (outcome, token string, err error) {
	if len(m.TokenIDs) == 0 {
		return "", "", fmt.Errorf("no CLOB tokens for %s", m.ConditionID)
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
	outcome = "Yes"
	if idx < len(m.Outcomes) && strings.TrimSpace(m.Outcomes[idx]) != "" {
		outcome = m.Outcomes[idx]
	}
	token = strings.TrimSpace(m.TokenIDs[idx])
	if token == "" {
		return "", "", fmt.Errorf("no CLOB tokens for %s", m.ConditionID)
	}
	return outcome, token, nil
}
