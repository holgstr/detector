package alert

import (
	"strings"
	"testing"
	"time"
)

func TestParseCommand(t *testing.T) {
	if ParseCommand("/start").Cmd != CmdStart {
		t.Fatal("start")
	}
	if ParseCommand("/help").Cmd != CmdHelp {
		t.Fatal("help")
	}
	if ParseCommand("/minsize").Cmd != CmdMinSizeShow {
		t.Fatal("show")
	}
	got := ParseCommand("/minsize@detectx_bot 100")
	if got.Cmd != CmdMinSizeSet || got.MinUSD != 100 {
		t.Fatalf("%+v", got)
	}
	got = ParseCommand("/min $40")
	if got.Cmd != CmdMinSizeSet || got.MinUSD != 40 {
		t.Fatalf("%+v", got)
	}
	got = ParseCommand("minsize 1,250")
	if got.Cmd != CmdMinSizeSet || got.MinUSD != 1250 {
		t.Fatalf("%+v", got)
	}
	if ParseCommand("hello").Cmd != CmdNone {
		t.Fatal("unknown")
	}
	if ParseCommand("/minsize nope").Cmd != CmdHelp {
		t.Fatal("bad amount → help")
	}

	got = ParseCommand("/net")
	if got.Cmd != CmdNet || got.Window != 24*time.Hour || got.Trader != "" {
		t.Fatalf("net default %+v", got)
	}
	got = ParseCommand("/net Flip 6h")
	if got.Cmd != CmdNet || got.Window != 6*time.Hour || got.Trader != "Flip" {
		t.Fatalf("name then window %+v", got)
	}
	got = ParseCommand("/net 6h Flip")
	if got.Cmd != CmdNet || got.Window != 6*time.Hour || got.Trader != "Flip" {
		t.Fatalf("window then name %+v", got)
	}
	got = ParseCommand("/net Flipadelphia 12")
	if got.Cmd != CmdNet || got.Window != 12*time.Hour || got.Trader != "Flipadelphia" {
		t.Fatalf("%+v", got)
	}
	got = ParseCommand("/net 1d")
	if got.Cmd != CmdNet || got.Window != 24*time.Hour {
		t.Fatalf("%+v", got)
	}
	got = ParseCommand("/net all")
	if got.Cmd != CmdNet || got.Trader != "" {
		t.Fatalf("all %+v", got)
	}
	if ParseCommand("/net 6h 12h").Cmd != CmdHelp {
		t.Fatal("two windows → help")
	}

	got = ParseCommand("/pos Andersson")
	if got.Cmd != CmdPos || got.Market != "Andersson" {
		t.Fatalf("pos %+v", got)
	}
	got = ParseCommand("/pos@detectx_bot Magdalena Andersson")
	if got.Cmd != CmdPos || got.Market != "Magdalena Andersson" {
		t.Fatalf("pos mention %+v", got)
	}
	got = ParseCommand("/holdings")
	if got.Cmd != CmdPos || got.Market != "" {
		t.Fatalf("pos empty %+v", got)
	}
	got = ParseCommand("/holders Andersson")
	if got.Cmd != CmdHolders || got.Market != "Andersson" {
		t.Fatalf("holders %+v", got)
	}
	got = ParseCommand("/holder@detectx_bot Magdalena Andersson")
	if got.Cmd != CmdHolders || got.Market != "Magdalena Andersson" {
		t.Fatalf("holders mention %+v", got)
	}

	got = ParseCommand("/port Flip")
	if got.Cmd != CmdPort || got.Trader != "Flip" || got.Limit != 0 {
		t.Fatalf("port %+v", got)
	}
	got = ParseCommand("/portfolio@detectx_bot Flipadelphia")
	if got.Cmd != CmdPort || got.Trader != "Flipadelphia" || got.Limit != 0 {
		t.Fatalf("port mention %+v", got)
	}
	got = ParseCommand("/port")
	if got.Cmd != CmdPort || got.Trader != "" || got.Limit != 0 {
		t.Fatalf("port empty %+v", got)
	}
	got = ParseCommand("/port 5 Flip")
	if got.Cmd != CmdPort || got.Trader != "Flip" || got.Limit != 5 {
		t.Fatalf("port top n %+v", got)
	}
	got = ParseCommand("/port 12 Flipadelphia extra")
	if got.Cmd != CmdPort || got.Trader != "Flipadelphia extra" || got.Limit != 12 {
		t.Fatalf("port top n name %+v", got)
	}
	got = ParseCommand("/port 5")
	if got.Cmd != CmdPort || got.Trader != "" || got.Limit != 5 {
		t.Fatalf("port n only %+v", got)
	}
	got = ParseCommand("/fullport")
	if got.Cmd != CmdFullPort || got.Limit != FullPortDefaultLimit {
		t.Fatalf("fullport %+v", got)
	}
	got = ParseCommand("/fullport@detectx_bot")
	if got.Cmd != CmdFullPort || got.Limit != FullPortDefaultLimit {
		t.Fatalf("fullport mention %+v", got)
	}
	got = ParseCommand("/fullport 5")
	if got.Cmd != CmdFullPort || got.Limit != 5 {
		t.Fatalf("fullport n %+v", got)
	}
	got = ParseCommand("/full-port 40")
	if got.Cmd != CmdFullPort || got.Limit != 40 {
		t.Fatalf("fullport alias %+v", got)
	}
	if ParseCommand("/fullport 5 extra").Cmd != CmdHelp || ParseCommand("/fullport 0").Cmd != CmdHelp {
		t.Fatal("fullport junk")
	}
	if !strings.Contains(HelpText(100), "/fullport 5") {
		t.Fatal(HelpText(100))
	}

	got = ParseCommand("/cash Flip")
	if got.Cmd != CmdCash || got.Trader != "Flip" {
		t.Fatalf("cash %+v", got)
	}
	got = ParseCommand("/cash@detectx_bot Flipadelphia extra")
	if got.Cmd != CmdCash || got.Trader != "Flipadelphia extra" {
		t.Fatalf("cash mention %+v", got)
	}
	got = ParseCommand("/cash")
	if got.Cmd != CmdCash || got.Trader != "" {
		t.Fatalf("cash empty %+v", got)
	}

	got = ParseCommand("/netvalue Flip")
	if got.Cmd != CmdNetValue || got.Trader != "Flip" {
		t.Fatalf("netvalue %+v", got)
	}
	got = ParseCommand("/net-value@detectx_bot Flipadelphia extra")
	if got.Cmd != CmdNetValue || got.Trader != "Flipadelphia extra" {
		t.Fatalf("netvalue mention %+v", got)
	}
	got = ParseCommand("/netvalue")
	if got.Cmd != CmdNetValue || got.Trader != "" {
		t.Fatalf("netvalue empty %+v", got)
	}

	if ParseCommand("/update").Cmd != CmdUpdate {
		t.Fatal("update")
	}
	if ParseCommand("/update@detectx_bot").Cmd != CmdUpdate {
		t.Fatal("update mention")
	}
	if ParseCommand("/pull").Cmd != CmdUpdate {
		t.Fatal("pull alias")
	}

	got = ParseCommand("/lasttrades")
	if got.Cmd != CmdLastTrades || got.Window != 24*time.Hour || got.Trader != "" || got.Market != "" {
		t.Fatalf("lasttrades default %+v", got)
	}
	got = ParseCommand("/lasttrades Flip 6h")
	if got.Cmd != CmdLastTrades || got.Window != 6*time.Hour || got.Trader != "Flip" || got.Market != "" {
		t.Fatalf("lasttrades trader window %+v", got)
	}
	got = ParseCommand("/trades 6h Flip Andersson")
	if got.Cmd != CmdLastTrades || got.Window != 6*time.Hour || got.Trader != "Flip" || got.Market != "Andersson" {
		t.Fatalf("lasttrades mixed %+v", got)
	}
	got = ParseCommand("/lasttrades@detectx_bot Magdalena Andersson 12h")
	if got.Cmd != CmdLastTrades || got.Window != 12*time.Hour || got.Trader != "Magdalena" || got.Market != "Andersson" {
		t.Fatalf("lasttrades market only %+v", got)
	}
	got = ParseCommand("/lasttrades all Andersson")
	if got.Cmd != CmdLastTrades || got.Trader != "" || got.Market != "Andersson" {
		t.Fatalf("lasttrades all market %+v", got)
	}
	got = ParseCommand("/last-trades Flipadelphia")
	if got.Cmd != CmdLastTrades || got.Trader != "Flipadelphia" || got.Market != "" {
		t.Fatalf("lasttrades trader only %+v", got)
	}
	if ParseCommand("/lasttrades 6h 12h").Cmd != CmdHelp {
		t.Fatal("two windows → help")
	}

	got = ParseCommand("/activity")
	if got.Cmd != CmdActivity || got.Window != 0 || got.Trader != "" || got.Market != "" {
		t.Fatalf("activity live %+v", got)
	}
	got = ParseCommand("/activity 6h")
	if got.Cmd != CmdActivity || got.Window != 6*time.Hour {
		t.Fatalf("activity window %+v", got)
	}
	got = ParseCommand("/act 1")
	if got.Cmd != CmdActivity || got.Window != time.Hour {
		t.Fatalf("activity bare hours %+v", got)
	}
	got = ParseCommand("/activity 15m")
	if got.Cmd != CmdActivity || got.Window != 15*time.Minute {
		t.Fatalf("activity minutes %+v", got)
	}
	got = ParseCommand("/activity 8d")
	if got.Cmd != CmdActivity || got.Window != 7*24*time.Hour {
		t.Fatalf("activity clamp %+v", got)
	}
	if ParseCommand("/activity 6h Flip").Cmd != CmdHelp {
		t.Fatal("activity extra → help")
	}
	if !strings.Contains(HelpText(100), "/activity 1h") {
		t.Fatal(HelpText(100))
	}

	got = ParseCommand("/pnl flip 12h")
	if got.Cmd != CmdPnL || got.Window != 12*time.Hour || got.Trader != "flip" || got.Market != "" || got.Lifetime {
		t.Fatalf("pnl window %+v", got)
	}
	got = ParseCommand("/pnl 1w Magdalena Andersson")
	if got.Cmd != CmdPnL || got.Window != 7*24*time.Hour || got.Trader != "Magdalena Andersson" || got.Market != "" {
		t.Fatalf("pnl week name %+v", got)
	}
	got = ParseCommand("/pnl flip all")
	if got.Cmd != CmdPnL || !got.Lifetime || got.Window != 0 || got.Trader != "flip" || got.Market != "" {
		t.Fatalf("pnl all %+v", got)
	}
	got = ParseCommand("/profit Flip Andersson")
	if got.Cmd != CmdPnL || got.Window != 0 || got.Lifetime || got.Trader != "Flip" || got.Market != "Andersson" {
		t.Fatalf("pnl market %+v", got)
	}
	got = ParseCommand("/pnl")
	if got.Cmd != CmdPnL || got.Trader != "" || got.Market != "" || got.Window != 0 {
		t.Fatalf("pnl empty %+v", got)
	}
	got = ParseCommand("/pnl flip 12h Andersson")
	if got.Cmd != CmdPnL || got.Window != 12*time.Hour || got.Trader != "flip Andersson" || got.Market != "" {
		t.Fatalf("pnl window keeps the name %+v", got)
	}
	if ParseCommand("/pnl flip all 12h").Cmd != CmdHelp || ParseCommand("/pnl 12h 1d").Cmd != CmdHelp {
		t.Fatal("two pnl windows → help")
	}
	if !strings.Contains(HelpText(100), "/pnl <trader> <window>") || !strings.Contains(HelpText(100), "/pnl <trader> <market>") {
		t.Fatal(HelpText(100))
	}

	if ParseCommand("/tracked").Cmd != CmdTracked {
		t.Fatal("tracked")
	}
	if ParseCommand("/wallets@detectx_bot").Cmd != CmdTracked {
		t.Fatal("tracked mention")
	}
	got = ParseCommand("/add Flipadelphia")
	if got.Cmd != CmdAdd || got.Query != "Flipadelphia" {
		t.Fatalf("add %+v", got)
	}
	got = ParseCommand("/track@detectx_bot 0x448861155279dbf833d041b963e3ac854599e319")
	if got.Cmd != CmdAdd || !strings.HasPrefix(got.Query, "0x4488") {
		t.Fatalf("add addr %+v", got)
	}
	got = ParseCommand("/unadd Flip")
	if got.Cmd != CmdUnadd || got.Query != "Flip" {
		t.Fatalf("unadd %+v", got)
	}
	got = ParseCommand("/remove SnowLover7")
	if got.Cmd != CmdUnadd || got.Query != "SnowLover7" {
		t.Fatalf("remove %+v", got)
	}

	got = ParseCommand("/kelly 42 55")
	if got.Cmd != CmdKelly || got.Price != 0.42 || got.FV != 0.55 {
		t.Fatalf("kelly cents %+v", got)
	}
	got = ParseCommand("/kelly@detectx_bot 0.40 0.50")
	if got.Cmd != CmdKelly || got.Price != 0.40 || got.FV != 0.50 {
		t.Fatalf("kelly mention %+v", got)
	}
	if ParseCommand("/kelly").Cmd != CmdKelly || ParseCommand("/kelly").Price != 0 {
		t.Fatal("kelly usage")
	}
	if ParseCommand("/kelly 42").Cmd != CmdHelp {
		t.Fatal("kelly one arg → help")
	}

	got = ParseCommand("/ob Andersson")
	if got.Cmd != CmdOB || got.Market != "Andersson" {
		t.Fatalf("ob %+v", got)
	}
	got = ParseCommand("/book@detectx_bot Magdalena Andersson")
	if got.Cmd != CmdOB || got.Market != "Magdalena Andersson" {
		t.Fatalf("ob mention %+v", got)
	}
	if ParseCommand("/orderbook").Cmd != CmdOB {
		t.Fatal("orderbook alias")
	}
	got = ParseCommand("/obp florida governor")
	if got.Cmd != CmdOBP || got.Market != "florida governor" {
		t.Fatalf("obp %+v", got)
	}
	got = ParseCommand("/obp@detectx_bot FL_GOV_2026.REP")
	if got.Cmd != CmdOBP || got.Market != "FL_GOV_2026.REP" {
		t.Fatalf("obp mention %+v", got)
	}
	got = ParseCommand("/obk florida governor")
	if got.Cmd != CmdOBK || got.Market != "florida governor" {
		t.Fatalf("obk %+v", got)
	}
	got = ParseCommand("/obk@detectx_bot KXFEDDECISION-26OCT-H0")
	if got.Cmd != CmdOBK || got.Market != "KXFEDDECISION-26OCT-H0" {
		t.Fatalf("obk mention %+v", got)
	}

	got = ParseCommand("/chart")
	if got.Cmd != CmdChart || got.Market != "" || got.Window != 24*time.Hour {
		t.Fatalf("chart default %+v", got)
	}
	got = ParseCommand("/chart@detectx_bot 6h Fed decision 2026")
	if got.Cmd != CmdChart || got.Market != "Fed decision 2026" || got.Window != 6*time.Hour {
		t.Fatalf("chart window first %+v", got)
	}
	got = ParseCommand("/chart Fed decision 2026 7d")
	if got.Cmd != CmdChart || got.Market != "Fed decision 2026" || got.Window != 7*24*time.Hour {
		t.Fatalf("chart window last %+v", got)
	}
	got = ParseCommand("/candles 1w")
	if got.Cmd != CmdChart || got.Market != "" || got.Window != 7*24*time.Hour {
		t.Fatalf("chart week %+v", got)
	}
	got = ParseCommand("/chart 24")
	if got.Cmd != CmdChart || got.Market != "" || got.Window != 24*time.Hour {
		t.Fatalf("chart bare hours %+v", got)
	}
	got = ParseCommand("/chartall 6h Fed decision")
	if got.Cmd != CmdChartAll || got.Market != "Fed decision" || got.Window != 6*time.Hour {
		t.Fatalf("chartall %+v", got)
	}
	got = ParseCommand("/chart-all")
	if got.Cmd != CmdChartAll || got.Market != "" || got.Window != 24*time.Hour {
		t.Fatalf("chartall default %+v", got)
	}
	got = ParseCommand("/chart 15m Andersson")
	if got.Cmd != CmdChart || got.Market != "Andersson" || got.Window != 15*time.Minute {
		t.Fatalf("chart minutes %+v", got)
	}
	if ParseCommand("/chart 6h 12h").Cmd != CmdHelp {
		t.Fatal("chart two windows")
	}

	got = ParseCommand("/volume")
	if got.Cmd != CmdVolume || got.Market != "" || got.Window != 24*time.Hour || got.Lifetime {
		t.Fatalf("volume default %+v", got)
	}
	got = ParseCommand("/volume@detectx_bot 6h Fed decision 2026")
	if got.Cmd != CmdVolume || got.Market != "Fed decision 2026" || got.Window != 6*time.Hour {
		t.Fatalf("volume window first %+v", got)
	}
	got = ParseCommand("/vol Fed decision 2026 7d")
	if got.Cmd != CmdVolume || got.Market != "Fed decision 2026" || got.Window != 7*24*time.Hour {
		t.Fatalf("volume window last %+v", got)
	}
	got = ParseCommand("/volume 1y")
	if got.Cmd != CmdVolume || got.Market != "" || got.Window != 365*24*time.Hour {
		t.Fatalf("volume year %+v", got)
	}
	got = ParseCommand("/volume all Aliens")
	if got.Cmd != CmdVolume || got.Market != "Aliens" || !got.Lifetime || got.Window != 0 {
		t.Fatalf("volume all %+v", got)
	}
	got = ParseCommand("/volume win all 3")
	if got.Cmd != CmdVolume || got.Market != "win all 3" || got.Lifetime || got.Window != 24*time.Hour {
		t.Fatalf("volume keeps all %+v", got)
	}
	got = ParseCommand("/volume 30d")
	if got.Cmd != CmdVolume || got.Window != 30*24*time.Hour {
		t.Fatalf("volume month %+v", got)
	}
	got = ParseCommand("/volume 1mo Andersson")
	if got.Cmd != CmdVolume || got.Market != "Andersson" || got.Window != 30*24*time.Hour {
		t.Fatalf("volume 1mo %+v", got)
	}
	if ParseCommand("/volume 6h 12h").Cmd != CmdHelp {
		t.Fatal("volume two windows")
	}
	if !strings.Contains(HelpText(100), "/volume <market> [24h]") {
		t.Fatal("help missing /volume")
	}
	got = ParseCommand("/rules Andersson")
	if got.Cmd != CmdRules || got.Market != "Andersson" {
		t.Fatalf("rules %+v", got)
	}
	got = ParseCommand("/rule")
	if got.Cmd != CmdRules || got.Market != "" {
		t.Fatalf("rules empty %+v", got)
	}
	if !strings.Contains(HelpText(100), "/rules <market>") {
		t.Fatal("help missing /rules")
	}
	got = ParseCommand("/chart 1m")
	if got.Cmd != CmdChart || got.Window != 15*time.Minute {
		t.Fatalf("chart min clamp %+v", got)
	}

	got = ParseCommand("/alert Andersson")
	if got.Cmd != CmdAlert || got.Market != "Andersson" || got.Price != 0 {
		t.Fatalf("alert %+v", got)
	}
	got = ParseCommand("/alert@detectx_bot Magdalena Andersson 32 1000")
	if got.Cmd != CmdAlert || got.Market != "Magdalena Andersson" || got.Price != 0.32 || got.MinSize != 1000 {
		t.Fatalf("alert one shot %+v", got)
	}
	got = ParseCommand("/alert")
	if got.Cmd != CmdAlert || got.Market != "" {
		t.Fatalf("alert list %+v", got)
	}
	got = ParseCommand("/alert 32 1000")
	if got.Cmd != CmdAlert || got.Market != "" || got.Price != 0.32 || got.MinSize != 1000 {
		t.Fatalf("alert price without market %+v", got)
	}
	got = ParseCommand("/unalert Andersson")
	if got.Cmd != CmdUnalert || got.Market != "Andersson" {
		t.Fatalf("unalert %+v", got)
	}
	if ParseCommand("/cancel").Cmd != CmdCancel {
		t.Fatal("cancel")
	}

	got = ParseCommand("/pricewatch Merz December NO 3")
	if got.Cmd != CmdPriceWatch || got.Market != "Merz December" || got.Outcome != "No" || got.Delta != 0.03 {
		t.Fatalf("pricewatch %+v", got)
	}
	got = ParseCommand("/pricewatch@detectx_bot Merz December YES 1.5")
	if got.Cmd != CmdPriceWatch || got.Market != "Merz December" || got.Outcome != "Yes" || got.Delta != 0.015 {
		t.Fatalf("pricewatch mention %+v", got)
	}
	got = ParseCommand("/price-watch Merz December 3c NO")
	if got.Cmd != CmdPriceWatch || got.Market != "Merz December" || got.Outcome != "No" || got.Delta != 0.03 {
		t.Fatalf("pricewatch swapped %+v", got)
	}
	got = ParseCommand("/pricewatch")
	if got.Cmd != CmdPriceWatch || got.Market != "" || got.Delta != 0 {
		t.Fatalf("pricewatch list %+v", got)
	}
	if ParseCommand("/pricewatch Merz 3").Cmd != CmdHelp {
		t.Fatal("pricewatch missing side → help")
	}
	got = ParseCommand("/pricewatch NO 3")
	if got.Cmd != CmdPriceWatch || got.Market != "" || got.Outcome != "No" || got.Delta != 0.03 {
		t.Fatalf("pricewatch side only %+v", got)
	}
	got = ParseCommand("/pricewatch 3c YES")
	if got.Cmd != CmdPriceWatch || got.Market != "" || got.Outcome != "Yes" || got.Delta != 0.03 {
		t.Fatalf("pricewatch swapped side only %+v", got)
	}
	got = ParseCommand("/unpricewatch Merz December NO")
	if got.Cmd != CmdUnpriceWatch || got.Market != "Merz December NO" {
		t.Fatalf("unpricewatch %+v", got)
	}
	got = ParseCommand("/mute@detectx_bot Next Chancellor")
	if got.Cmd != CmdMute || got.Market != "Next Chancellor" {
		t.Fatalf("mute %+v", got)
	}
	got = ParseCommand("/untrack Merz")
	if got.Cmd != CmdMute || got.Market != "Merz" {
		t.Fatalf("untrack alias %+v", got)
	}
	got = ParseCommand("/muted")
	if got.Cmd != CmdMute || got.Market != "" {
		t.Fatalf("muted list %+v", got)
	}
	got = ParseCommand("/unmute Next Chancellor")
	if got.Cmd != CmdUnmute || got.Market != "Next Chancellor" {
		t.Fatalf("unmute %+v", got)
	}
	got = ParseCommand("/muteword@detectx_bot Bitcoin")
	if got.Cmd != CmdMuteWord || got.Query != "Bitcoin" {
		t.Fatalf("muteword %+v", got)
	}
	got = ParseCommand("/mute word up or down")
	if got.Cmd != CmdMuteWord || got.Query != "up or down" {
		t.Fatalf("mute word %+v", got)
	}
	got = ParseCommand("/mute keyword")
	if got.Cmd != CmdMuteWord || got.Query != "" {
		t.Fatalf("mute keyword list %+v", got)
	}
	got = ParseCommand("/unmuteword bitcoin")
	if got.Cmd != CmdUnmuteWord || got.Query != "bitcoin" {
		t.Fatalf("unmuteword %+v", got)
	}
	got = ParseCommand("/unmute word bitcoin")
	if got.Cmd != CmdUnmuteWord || got.Query != "bitcoin" {
		t.Fatalf("unmute word %+v", got)
	}
	if !strings.Contains(HelpText(100), "/mute <market>") || !strings.Contains(HelpText(100), "/unmute <market>") || !strings.Contains(HelpText(100), "/muteword <word>") || !strings.Contains(HelpText(100), "/unmuteword <word>") {
		t.Fatal(HelpText(100))
	}
}

func TestEffectiveMinUSD(t *testing.T) {
	s := &State{}
	if s.EffectiveMinUSD(100) != 100 {
		t.Fatal("fallback")
	}
	s.SetMinUSD(0)
	if s.EffectiveMinUSD(100) != 0 {
		t.Fatal("zero is a real override")
	}
	s.SetMinUSD(75)
	if s.EffectiveMinUSD(100) != 75 {
		t.Fatal("override")
	}
}
