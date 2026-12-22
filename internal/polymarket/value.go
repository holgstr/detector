package polymarket

import (
	"context"
	"fmt"
	"net/url"
)

// FetchValue loads a wallet's marked portfolio value from /v2/value.
// That figure is open holdings marked to market, plus unresolved combo
// positions at cost. Cash sitting on the profile is not included.
func (c *Client) FetchValue(ctx context.Context, address string) (float64, error) {
	addr, ok := ParseWalletAddress(address)
	if !ok {
		return 0, fmt.Errorf("invalid wallet %q", address)
	}
	q := url.Values{}
	q.Set("user", addr)
	var env struct {
		Data *struct {
			ProxyWallet string  `json:"proxy_wallet"`
			Value       float64 `json:"value"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, c.dataAPI()+"/v2/value?"+q.Encode(), &env); err != nil {
		return 0, err
	}
	if env.Data == nil {
		return 0, fmt.Errorf("no portfolio value for %s", addr)
	}
	return env.Data.Value, nil
}
