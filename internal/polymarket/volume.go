package polymarket

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// MarketVolume is Polymarket's published traded volume for one market.
// Day, Week, Month, and Year are the rolling 24h, 7d, 30d, and 365d totals.
// All is lifetime volume. Figures are USDC notional.
type MarketVolume struct {
	Day   float64
	Week  float64
	Month float64
	Year  float64
	All   float64
}

type gammaVolumeMarket struct {
	Volume24hr     float64 `json:"volume24hr"`
	Volume1wk      float64 `json:"volume1wk"`
	Volume1mo      float64 `json:"volume1mo"`
	Volume1yr      float64 `json:"volume1yr"`
	VolumeNum      float64 `json:"volumeNum"`
	Volume         any     `json:"volume"`
	Volume24hrClob float64 `json:"volume24hrClob"`
	Volume1wkClob  float64 `json:"volume1wkClob"`
	Volume1moClob  float64 `json:"volume1moClob"`
	Volume1yrClob  float64 `json:"volume1yrClob"`
	VolumeClob     float64 `json:"volumeClob"`
}

// FetchMarketVolume loads Gamma's published volume for a condition id.
// The site total is preferred; the CLOB-only field fills a zero site total.
func (c *Client) FetchMarketVolume(ctx context.Context, conditionID string) (MarketVolume, error) {
	conditionID = strings.TrimSpace(conditionID)
	if conditionID == "" {
		return MarketVolume{}, fmt.Errorf("empty condition id")
	}
	u := c.gammaAPI() + "/markets?condition_ids=" + url.QueryEscape(conditionID)
	var markets []gammaVolumeMarket
	if err := c.getJSON(ctx, u, &markets); err != nil {
		return MarketVolume{}, err
	}
	if len(markets) == 0 {
		return MarketVolume{}, fmt.Errorf("no market found for condition %s", conditionID)
	}
	g := markets[0]
	return MarketVolume{
		Day:   coalesceVolume(g.Volume24hr, g.Volume24hrClob),
		Week:  coalesceVolume(g.Volume1wk, g.Volume1wkClob),
		Month: coalesceVolume(g.Volume1mo, g.Volume1moClob),
		Year:  coalesceVolume(g.Volume1yr, g.Volume1yrClob),
		All:   coalesceVolume(firstFloat(g.VolumeNum, g.Volume), g.VolumeClob),
	}, nil
}

func coalesceVolume(published, clob float64) float64 {
	if published != 0 {
		return published
	}
	return clob
}
