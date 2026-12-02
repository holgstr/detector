package polymarket

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// UserPnLPoint is one cumulative observation from /v2/user-pnl.
// A nil amount means that field was not covered. It is not zero.
type UserPnLPoint struct {
	Timestamp   int64
	PositionPnL *float64 // realized + unrealized
	RealizedPnL *float64
}

// UserPnLSeries is a wallet's cumulative PnL on one grid.
type UserPnLSeries struct {
	ProxyWallet    string
	Interval       string
	Fidelity       string
	SourceFidelity string
	Points         []UserPnLPoint
}

// FetchUserPnL loads the cumulative PnL series for a proxy wallet.
// interval is max, all, 1m, 1w, 1d, 12h, or 6h. fidelity is 1d, 18h, 12h, 3h, or 1h.
func (c *Client) FetchUserPnL(ctx context.Context, user, interval, fidelity string) (UserPnLSeries, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return UserPnLSeries{}, fmt.Errorf("user wallet required")
	}
	q := url.Values{}
	q.Set("user", user)
	if interval = strings.TrimSpace(interval); interval != "" {
		q.Set("interval", interval)
	}
	if fidelity = strings.TrimSpace(fidelity); fidelity != "" {
		q.Set("fidelity", fidelity)
	}
	var env struct {
		Data *userPnLWire `json:"data"`
	}
	if err := c.getJSON(ctx, c.dataAPI()+"/v2/user-pnl?"+q.Encode(), &env); err != nil {
		return UserPnLSeries{}, err
	}
	if env.Data == nil {
		return UserPnLSeries{}, fmt.Errorf("no pnl for %s", user)
	}
	return env.Data.series(), nil
}

type userPnLWire struct {
	ProxyWallet    string             `json:"proxy_wallet"`
	Interval       string             `json:"interval"`
	Fidelity       string             `json:"fidelity"`
	SourceFidelity string             `json:"source_fidelity"`
	Points         []userPnLPointWire `json:"points"`
}

type userPnLPointWire struct {
	Timestamp   int64    `json:"timestamp"`
	PositionPnL *float64 `json:"position_pnl"`
	RealizedPnL *float64 `json:"realized_pnl"`
}

func (w userPnLWire) series() UserPnLSeries {
	out := UserPnLSeries{
		ProxyWallet:    w.ProxyWallet,
		Interval:       w.Interval,
		Fidelity:       w.Fidelity,
		SourceFidelity: w.SourceFidelity,
		Points:         make([]UserPnLPoint, 0, len(w.Points)),
	}
	for _, p := range w.Points {
		out.Points = append(out.Points, UserPnLPoint{
			Timestamp:   p.Timestamp,
			PositionPnL: p.PositionPnL,
			RealizedPnL: p.RealizedPnL,
		})
	}
	return out
}

// LegPnL is the position's cumulative profit: realized plus unrealized.
// When those components are both zero, total_pnl is used.
func (p Position) LegPnL() float64 {
	if p.RealizedPnL != 0 || p.UnrealizedPnL != 0 {
		return p.RealizedPnL + p.UnrealizedPnL
	}
	return p.TotalPnL
}
