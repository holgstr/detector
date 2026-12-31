package alert

import (
	"context"
	"strings"

	"github.com/holgstr/detector/internal/sharps"
)

// NetValueUsage is the reply when /netvalue has no trader (or "all").
const NetValueUsage = "Usage: /netvalue <trader> — current market value plus pUSD cash on that Polymarket profile."

// ResolveNetValueWallet requires exactly one trader (tracked or a Polymarket name/wallet).
func ResolveNetValueWallet(ctx context.Context, api userLookup, query string) (sharps.Wallet, string) {
	q := strings.TrimSpace(query)
	if q == "" || strings.EqualFold(q, "all") {
		return sharps.Wallet{}, NetValueUsage
	}
	return ResolveAnyTrader(ctx, api, q)
}

// FormatNetValue is the Telegram body for /netvalue.
// Market is the marked portfolio value; cash is pUSD on the profile; net is the sum.
func FormatNetValue(name string, market, cash float64) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Wallet"
	}
	return name + "\nMarket " + formatCashUSD(market) + "\nCash " + formatCashUSD(cash) + "\nNet " + formatCashUSD(market+cash)
}
