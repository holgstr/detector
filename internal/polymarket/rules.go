package polymarket

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// MarketRules is the resolution text Polymarket shows on a market's Rules tab.
type MarketRules struct {
	Description      string
	ResolutionSource string
}

type gammaRulesMarket struct {
	Description      string `json:"description"`
	ResolutionSource string `json:"resolutionSource"`
}

// FetchMarketRules loads the Gamma description and resolution source for a condition id.
func (c *Client) FetchMarketRules(ctx context.Context, conditionID string) (MarketRules, error) {
	conditionID = strings.TrimSpace(conditionID)
	if conditionID == "" {
		return MarketRules{}, fmt.Errorf("empty condition id")
	}
	u := c.gammaAPI() + "/markets?condition_ids=" + url.QueryEscape(conditionID)
	var markets []gammaRulesMarket
	if err := c.getJSON(ctx, u, &markets); err != nil {
		return MarketRules{}, err
	}
	if len(markets) == 0 {
		return MarketRules{}, fmt.Errorf("no market found for condition %s", conditionID)
	}
	g := markets[0]
	return MarketRules{
		Description:      strings.TrimSpace(g.Description),
		ResolutionSource: strings.TrimSpace(g.ResolutionSource),
	}, nil
}
