package alert

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Command is an inbound Telegram chat action.
type Command int

const (
	CmdNone Command = iota
	CmdStart
	CmdHelp
	CmdMinSizeShow
	CmdMinSizeSet
	CmdNet
	CmdPos
	CmdHolders
	CmdPort
	CmdFullPort
	CmdCash
	CmdNetValue
	CmdLastTrades
	CmdActivity
	CmdUpdate
	CmdTracked
	CmdAdd
	CmdUnadd
	CmdKelly
	CmdOB
	CmdOBP
	CmdOBK
	CmdAlert
	CmdUnalert
	CmdPriceWatch
	CmdUnpriceWatch
	CmdMute
	CmdUnmute
	CmdMuteWord
	CmdUnmuteWord
	CmdCancel
	CmdOther
	CmdChart
	CmdChartAll
	CmdVolume
	CmdRules
	CmdPnL
)

// ParsedCommand is a recognized chat line.
type ParsedCommand struct {
	Cmd      Command
	MinUSD   float64
	Window   time.Duration
	Trader   string
	Market   string
	Query    string
	Price    float64
	FV       float64
	MinSize  float64
	Outcome  string
	Delta    float64
	Limit    int
	Lifetime bool // /pnl all: latest cumulative account PnL
	// TrackMarket is the Polymarket ref /other should remember for this reply.
	// Empty means the command's Market.
	TrackMarket string
}

// ParseCommand understands /start, /help, /minsize [amount], /net [Nh|trader], /pos [market], /holders [market], /port [N] [trader], /fullport [N], /cash [trader], /netvalue [trader], /pnl [trader] [window|market], /lasttrades [trader] [market] [Nh], /activity [window], /tracked, /add, /unadd, /kelly, /ob, /obp, /obk, /chart [market] [window], /chartall [market] [window], /volume [market] [window], /rules [market], /other, /alert, /unalert, /pricewatch, /unpricewatch, /mute, /unmute, /muteword, /unmuteword, /cancel, and /update.
func ParseCommand(text string) ParsedCommand {
	line := strings.TrimSpace(text)
	if line == "" {
		return ParsedCommand{}
	}
	line = stripBotMention(line)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ParsedCommand{}
	}
	verb := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	rest := ""
	if len(fields) > 1 {
		rest = strings.Join(fields[1:], " ")
	}

	switch verb {
	case "start":
		return ParsedCommand{Cmd: CmdStart}
	case "help":
		return ParsedCommand{Cmd: CmdHelp}
	case "minsize", "min", "minusd", "min-usd", "min_usd":
		if strings.TrimSpace(rest) == "" {
			return ParsedCommand{Cmd: CmdMinSizeShow}
		}
		v, ok := parseUSDAmount(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		if v < 0 {
			v = 0
		}
		return ParsedCommand{Cmd: CmdMinSizeSet, MinUSD: v}
	case "net", "delta", "netpos", "exposure":
		w, trader, ok := parseNetArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdNet, Window: w, Trader: trader}
	case "pos", "position", "positions", "holdings":
		return ParsedCommand{Cmd: CmdPos, Market: strings.TrimSpace(rest)}
	case "holders", "holder":
		return ParsedCommand{Cmd: CmdHolders, Market: strings.TrimSpace(rest)}
	case "port", "portfolio":
		limit, trader := parsePortArgs(rest)
		return ParsedCommand{Cmd: CmdPort, Trader: trader, Limit: limit}
	case "fullport", "full-port", "full_port", "fullportfolio":
		limit, ok := parseFullPortArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdFullPort, Limit: limit}
	case "cash":
		return ParsedCommand{Cmd: CmdCash, Trader: strings.TrimSpace(rest)}
	case "netvalue", "net-value", "net_value":
		return ParsedCommand{Cmd: CmdNetValue, Trader: strings.TrimSpace(rest)}
	case "pnl", "profit":
		w, trader, market, lifetime, ok := parsePnLArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdPnL, Window: w, Trader: trader, Market: market, Lifetime: lifetime}
	case "lasttrades", "lasttrade", "last-trades", "last_trades", "trades":
		w, trader, market, ok := parseLastTradesArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdLastTrades, Window: w, Trader: trader, Market: market}
	case "activity", "act":
		w, ok := parseActivityArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdActivity, Window: w}
	case "update", "upgrade", "pull", "deploy":
		return ParsedCommand{Cmd: CmdUpdate}
	case "tracked", "tracking", "wallets":
		return ParsedCommand{Cmd: CmdTracked}
	case "add", "track":
		return ParsedCommand{Cmd: CmdAdd, Query: strings.TrimSpace(rest)}
	case "unadd", "remove":
		return ParsedCommand{Cmd: CmdUnadd, Query: strings.TrimSpace(rest)}
	case "mute", "muted", "untrack":
		if word, ok := muteWordPrefix(rest); ok {
			return ParsedCommand{Cmd: CmdMuteWord, Query: word}
		}
		return ParsedCommand{Cmd: CmdMute, Market: strings.TrimSpace(rest)}
	case "unmute":
		if word, ok := muteWordPrefix(rest); ok {
			return ParsedCommand{Cmd: CmdUnmuteWord, Query: word}
		}
		return ParsedCommand{Cmd: CmdUnmute, Market: strings.TrimSpace(rest)}
	case "muteword", "mute-word", "mutekeyword", "mute_word":
		return ParsedCommand{Cmd: CmdMuteWord, Query: strings.TrimSpace(rest)}
	case "unmuteword", "unmute-word", "unmutekeyword", "unmute_word":
		return ParsedCommand{Cmd: CmdUnmuteWord, Query: strings.TrimSpace(rest)}
	case "kelly", "k":
		if strings.TrimSpace(rest) == "" {
			return ParsedCommand{Cmd: CmdKelly}
		}
		price, fv, ok := parseKellyArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdKelly, Price: price, FV: fv}
	case "ob", "orderbook", "order-book", "order_book", "book":
		return ParsedCommand{Cmd: CmdOB, Market: strings.TrimSpace(rest)}
	case "obp", "pascal", "pascalbook", "pascal-book":
		return ParsedCommand{Cmd: CmdOBP, Market: strings.TrimSpace(rest)}
	case "obk":
		return ParsedCommand{Cmd: CmdOBK, Market: strings.TrimSpace(rest)}
	case "chartall", "chart-all", "chartsall":
		window, market, ok := parseChartArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdChartAll, Market: market, Window: window}
	case "chart", "charts", "candle", "candles":
		window, market, ok := parseChartArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdChart, Market: market, Window: window}
	case "volume", "vol":
		window, market, lifetime, ok := parseVolumeArgs(rest)
		if !ok {
			return ParsedCommand{Cmd: CmdHelp}
		}
		return ParsedCommand{Cmd: CmdVolume, Market: market, Window: window, Lifetime: lifetime}
	case "rules", "rule":
		return ParsedCommand{Cmd: CmdRules, Market: strings.TrimSpace(rest)}
	case "alert", "pricealert", "price-alert", "askalert", "ask-alert", "bidalert", "bid-alert":
		return parseAlertCommand(rest)
	case "unalert", "un-alert", "delalert", "stopalert":
		return ParsedCommand{Cmd: CmdUnalert, Market: strings.TrimSpace(rest)}
	case "pricewatch", "price-watch", "price_watch":
		return parsePriceWatchCommand(rest)
	case "unpricewatch", "un-pricewatch", "un_pricewatch", "stoppricewatch":
		return ParsedCommand{Cmd: CmdUnpriceWatch, Market: strings.TrimSpace(rest)}
	case "cancel":
		return ParsedCommand{Cmd: CmdCancel}
	case "other":
		return ParsedCommand{Cmd: CmdOther}
	default:
		return ParsedCommand{}
	}
}

// parseChartArgs reads an optional window (6h, 24h, 7d, 1w, 90m) and the
// rest as the market. A bare number is hours only when it is the whole
// argument (/chart 24), so a year inside a name stays part of the market.
// Two windows are rejected. The default window is 24h.
func parseChartArgs(rest string) (time.Duration, string, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 1 {
		if d, ok := parseWindowToken(fields[0]); ok && !chartWindowHasUnit(fields[0]) {
			return ClampChartWindow(d), "", true
		}
	}
	window := defaultChartWindow
	saw := false
	var parts []string
	for _, tok := range fields {
		d, ok := parseChartWindow(tok)
		if !ok {
			parts = append(parts, tok)
			continue
		}
		if saw {
			return 0, "", false
		}
		window = ClampChartWindow(d)
		saw = true
	}
	return window, strings.Join(parts, " "), true
}

// parseVolumeArgs reads an optional window and the rest as the market.
// The default window is 24h. "all" is lifetime, and only as the first or last
// token so the word can still appear inside a market name. A bare number is
// hours only when it is the whole argument. Two windows are rejected.
// 1w, 7d, 30d, 1mo, and 1y are the published week, month, and year totals.
func parseVolumeArgs(rest string) (time.Duration, string, bool, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 1 {
		if volumeLifetimeToken(fields[0]) {
			return 0, "", true, true
		}
		if d, ok := parseWindowToken(fields[0]); ok && !chartWindowHasUnit(fields[0]) {
			return d, "", false, true
		}
	}
	window := defaultVolumeWindow
	saw := false
	lifetime := false
	var parts []string
	for i, tok := range fields {
		if volumeLifetimeToken(tok) && (i == 0 || i == len(fields)-1) {
			if saw {
				return 0, "", false, false
			}
			lifetime = true
			saw = true
			continue
		}
		d, ok := parseVolumeWindow(tok)
		if !ok {
			parts = append(parts, tok)
			continue
		}
		if saw {
			return 0, "", false, false
		}
		window = d
		saw = true
	}
	if lifetime {
		window = 0
	}
	return window, strings.Join(parts, " "), lifetime, true
}

func volumeLifetimeToken(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), "all")
}

func parseVolumeWindow(tok string) (time.Duration, bool) {
	if d, ok := parseChartWindow(tok); ok {
		return d, true
	}
	if d, ok := parseYearToken(tok); ok {
		return d, true
	}
	return parseMonthToken(tok)
}

func parseYearToken(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "+")
	switch {
	case strings.HasSuffix(s, "years"):
		s = strings.TrimSuffix(s, "years")
	case strings.HasSuffix(s, "year"):
		s = strings.TrimSuffix(s, "year")
	case strings.HasSuffix(s, "yrs"):
		s = strings.TrimSuffix(s, "yrs")
	case strings.HasSuffix(s, "yr"):
		s = strings.TrimSuffix(s, "yr")
	case strings.HasSuffix(s, "y"):
		s = strings.TrimSuffix(s, "y")
	default:
		return 0, false
	}
	return scaledDuration(s, volumeYear)
}

func parseMonthToken(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "+")
	switch {
	case strings.HasSuffix(s, "months"):
		s = strings.TrimSuffix(s, "months")
	case strings.HasSuffix(s, "month"):
		s = strings.TrimSuffix(s, "month")
	case strings.HasSuffix(s, "mo"):
		s = strings.TrimSuffix(s, "mo")
	default:
		return 0, false
	}
	return scaledDuration(s, volumeMonth)
}

func scaledDuration(s string, unit time.Duration) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return time.Duration(v * float64(unit)), true
}

func parseChartWindow(tok string) (time.Duration, bool) {
	if !chartWindowHasUnit(tok) {
		return 0, false
	}
	if d, ok := parseWindowToken(tok); ok {
		return d, true
	}
	return parseWeekToken(tok)
}

func chartWindowHasUnit(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "+")
	for _, suf := range []string{
		"hours", "hour", "hrs", "hr", "h",
		"minutes", "minute", "mins", "min", "m",
		"days", "day", "d",
		"weeks", "week", "w",
	} {
		if strings.HasSuffix(s, suf) && strings.TrimSuffix(s, suf) != "" {
			return true
		}
	}
	return false
}

func parseWeekToken(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "+")
	switch {
	case strings.HasSuffix(s, "weeks"):
		s = strings.TrimSuffix(s, "weeks")
	case strings.HasSuffix(s, "week"):
		s = strings.TrimSuffix(s, "week")
	case strings.HasSuffix(s, "w"):
		s = strings.TrimSuffix(s, "w")
	default:
		return 0, false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return time.Duration(v * float64(7*24*time.Hour)), true
}

func parseAlertCommand(rest string) ParsedCommand {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return ParsedCommand{Cmd: CmdAlert}
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		price, minSize, ok := ParseAlertConfirm(strings.Join(fields[len(fields)-2:], " "))
		if ok {
			market := strings.TrimSpace(strings.Join(fields[:len(fields)-2], " "))
			return ParsedCommand{Cmd: CmdAlert, Market: market, Price: price, MinSize: minSize}
		}
	}
	return ParsedCommand{Cmd: CmdAlert, Market: rest}
}

func parsePriceWatchCommand(rest string) ParsedCommand {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return ParsedCommand{Cmd: CmdPriceWatch}
	}
	market, outcome, delta, ok := parsePriceWatchArgs(rest)
	if !ok {
		return ParsedCommand{Cmd: CmdHelp}
	}
	return ParsedCommand{Cmd: CmdPriceWatch, Market: market, Outcome: outcome, Delta: delta}
}

// parsePriceWatchArgs reads "<market> YES|NO <cents>", "<market> <cents> YES|NO",
// or just "YES|NO <cents>" when the market should come from the previous command.
// Delta is returned in probability units (3 cents → 0.03).
func parsePriceWatchArgs(rest string) (market, outcome string, delta float64, ok bool) {
	fields := strings.Fields(rest)
	if len(fields) == 2 {
		if d, okd := parseDeltaCents(fields[1]); okd {
			if side, oks := parseSide(fields[0]); oks {
				return "", side, d, true
			}
		}
		if d, okd := parseDeltaCents(fields[0]); okd {
			if side, oks := parseSide(fields[1]); oks {
				return "", side, d, true
			}
		}
		return "", "", 0, false
	}
	if len(fields) < 3 {
		return "", "", 0, false
	}
	last := fields[len(fields)-1]
	prev := fields[len(fields)-2]
	market = strings.TrimSpace(strings.Join(fields[:len(fields)-2], " "))
	if market == "" {
		return "", "", 0, false
	}
	if d, okd := parseDeltaCents(last); okd {
		if side, oks := parseSide(prev); oks {
			return market, side, d, true
		}
	}
	if d, okd := parseDeltaCents(prev); okd {
		if side, oks := parseSide(last); oks {
			return market, side, d, true
		}
	}
	return "", "", 0, false
}

func parseSide(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes":
		return "Yes", true
	case "no":
		return "No", true
	default:
		return "", false
	}
}

func parseDeltaCents(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "¢")
	s = strings.TrimSuffix(s, "c")
	s = strings.TrimSuffix(s, "C")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v >= 100 {
		return 0, false
	}
	return v / 100, true
}

// parsePnLArgs reads /pnl <trader> <window> or /pnl <trader> <market>.
// A window (12h, 1d, 1w, a bare number of hours) is the account series, and
// every other word is the trader, so a multi-word name still works.
// "all" is that account's latest cumulative PnL. With no window, the first
// word is the trader and the rest is the market. Two time specs are rejected.
func parsePnLArgs(rest string) (window time.Duration, trader, market string, lifetime, ok bool) {
	var parts []string
	sawWindow := false
	for _, tok := range strings.Fields(rest) {
		if strings.EqualFold(tok, "all") {
			if sawWindow || lifetime {
				return 0, "", "", false, false
			}
			lifetime = true
			continue
		}
		if d, okd := parsePnLWindow(tok); okd {
			if sawWindow || lifetime {
				return 0, "", "", false, false
			}
			window = d
			sawWindow = true
			continue
		}
		parts = append(parts, tok)
	}
	if sawWindow || lifetime {
		return window, strings.Join(parts, " "), "", lifetime, true
	}
	trader, market = splitTraderMarket(parts)
	return 0, trader, market, false, true
}

func parsePnLWindow(tok string) (time.Duration, bool) {
	if d, ok := parseChartWindow(tok); ok {
		return d, true
	}
	return parseWindowToken(tok)
}

// parseActivityArgs reads /activity or /activity <window>. A bare number is hours.
// Empty is the live tape (window 0). Anything that is not one window is rejected.
func parseActivityArgs(rest string) (time.Duration, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, true
	}
	if len(fields) != 1 {
		return 0, false
	}
	d, ok := parseWindowToken(fields[0])
	if !ok {
		return 0, false
	}
	return clampActivityWindow(d), true
}

func parseLastTradesArgs(rest string) (time.Duration, string, string, bool) {
	window := defaultNetWindow
	var parts []string
	sawWindow := false
	for _, tok := range strings.Fields(rest) {
		if d, ok := parseWindowToken(tok); ok {
			if sawWindow {
				return 0, "", "", false
			}
			window = clampNetWindow(d)
			sawWindow = true
			continue
		}
		parts = append(parts, tok)
	}
	trader, market := splitTraderMarket(parts)
	return window, trader, market, true
}

// splitTraderMarket takes the first token as a trader candidate (resolved later
// against tracked names, then Polymarket). "all" means every tracked wallet.
func splitTraderMarket(parts []string) (trader, market string) {
	if len(parts) == 0 {
		return "", ""
	}
	if strings.EqualFold(parts[0], "all") {
		return "", strings.Join(parts[1:], " ")
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func parseNetArgs(rest string) (time.Duration, string, bool) {
	window := defaultNetWindow
	var nameParts []string
	sawWindow := false
	for _, tok := range strings.Fields(rest) {
		if strings.EqualFold(tok, "all") {
			continue
		}
		if d, ok := parseWindowToken(tok); ok {
			if sawWindow {
				return 0, "", false
			}
			window = clampNetWindow(d)
			sawWindow = true
			continue
		}
		nameParts = append(nameParts, tok)
	}
	return window, strings.Join(nameParts, " "), true
}

func parseWindowToken(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return 0, false
	}
	if s == "all" {
		return 0, false
	}
	mult := time.Hour
	switch {
	case strings.HasSuffix(s, "hours"):
		s = strings.TrimSuffix(s, "hours")
	case strings.HasSuffix(s, "hour"):
		s = strings.TrimSuffix(s, "hour")
	case strings.HasSuffix(s, "hrs"):
		s = strings.TrimSuffix(s, "hrs")
	case strings.HasSuffix(s, "hr"):
		s = strings.TrimSuffix(s, "hr")
	case strings.HasSuffix(s, "h"):
		s = strings.TrimSuffix(s, "h")
	case strings.HasSuffix(s, "minutes"):
		s = strings.TrimSuffix(s, "minutes")
		mult = time.Minute
	case strings.HasSuffix(s, "minute"):
		s = strings.TrimSuffix(s, "minute")
		mult = time.Minute
	case strings.HasSuffix(s, "mins"):
		s = strings.TrimSuffix(s, "mins")
		mult = time.Minute
	case strings.HasSuffix(s, "min"):
		s = strings.TrimSuffix(s, "min")
		mult = time.Minute
	case strings.HasSuffix(s, "m"):
		s = strings.TrimSuffix(s, "m")
		mult = time.Minute
	case strings.HasSuffix(s, "days"):
		s = strings.TrimSuffix(s, "days")
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "day"):
		s = strings.TrimSuffix(s, "day")
		mult = 24 * time.Hour
	case strings.HasSuffix(s, "d"):
		s = strings.TrimSuffix(s, "d")
		mult = 24 * time.Hour
	default:
		for _, r := range s {
			if !unicode.IsDigit(r) && r != '.' {
				return 0, false
			}
		}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return time.Duration(v * float64(mult)), true
}

// muteWordPrefix is the keyword after /mute word or /unmute keyword.
// ok is false when the line is a normal market mute.
func muteWordPrefix(rest string) (string, bool) {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", false
	}
	switch strings.ToLower(fields[0]) {
	case "word", "keyword":
		return strings.TrimSpace(strings.Join(fields[1:], " ")), true
	default:
		return "", false
	}
}

func stripBotMention(text string) string {
	if !strings.HasPrefix(text, "/") {
		return text
	}
	cmd, rest, found := strings.Cut(text, " ")
	at := strings.IndexByte(cmd, '@')
	if at <= 1 {
		return text
	}
	cmd = cmd[:at]
	if found {
		return cmd + " " + rest
	}
	return cmd
}

// parsePortArgs reads an optional leading count (/port 5 Flip) and the trader name.
// The count is how many top holdings to keep after the usual market-value sort.
func parsePortArgs(rest string) (limit int, trader string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return 0, ""
	}
	fields := strings.Fields(rest)
	if n, ok := parsePositiveInt(fields[0]); ok {
		return n, strings.TrimSpace(strings.Join(fields[1:], " "))
	}
	return 0, rest
}

// parseFullPortArgs reads an optional count (/fullport 5). Empty means the default top 20.
func parseFullPortArgs(rest string) (limit int, ok bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return FullPortDefaultLimit, true
	}
	fields := strings.Fields(rest)
	if len(fields) != 1 {
		return 0, false
	}
	n, ok := parsePositiveInt(fields[0])
	if !ok {
		return 0, false
	}
	return n, true
}

func parsePositiveInt(s string) (int, bool) {
	if s == "" || len(s) > 6 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseUSDAmount(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimSuffix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// HelpText lists chat commands.
func HelpText(minUSD float64) string {
	return fmt.Sprintf("Commands:\n/minsize — show min size (now %s)\n/minsize 100 — hide fills under $100 after aggregating same-market same-direction trades\n/net — net share changes in the last 24h with effective avg price (flat markets omitted)\n/net 6h Flip — same as /net Flip 6h (short names match tracked wallets; an exact name or wallet works even if untracked)\n/pos <market> — tracked holdings (words, slug, or URL; ambiguous names prefer large tracked nets)\n/holders <market> — top 10 holders on each side, netted when a wallet holds both (words, slug, or URL)\n/port <trader> — that trader's open non-sports nets of $100+, shares sorted by market value (any Polymarket name)\n/port 5 <trader> — same list, only the top 5 by market value\n/fullport — top 20 of the net non-sports book across tracked wallets ($100+, by market value); (n) is how many wallets are net that side\n/fullport 5 — same list, only the top 5\n/cash <trader> — pUSD cash on that Polymarket profile (name or wallet)\n/netvalue <trader> — current market value plus pUSD cash on that Polymarket profile (name or wallet)\n/pnl <trader> <window> — that account's marked PnL over the window (12h, 1d, 1w, or all)\n/pnl <trader> <market> — total profit since the position opened, netted across every option on the event (words, slug, or URL). Replying to one market, or omitting it after a market command, fills the market in. Replying to a fill, /cash, /port, or a one-trader /net fills the trader in\n/lasttrades — fills in the last 24h (sports excluded; trader, market, and window are optional)\n/lasttrades Flip Andersson 6h — one trader in one market; names resolve even if untracked; omit the trader to use all tracked wallets\n/activity — latest public fills at or above min size (the polymarket.com/activity tape: who bought or sold, the price, and the dollars; sports included). Reply to a message that names one market for that market's tape\n/activity 1h — that tape for the window (1m–7d; 15m, 6h, 1d). A long window shows the largest fills. A reply still limits it to that market\n/kelly <price> <fv> — full / half / 1/3 / 1/4 Kelly %% of bankroll (cents or 0–1)\n/ob <market> — Yes CLOB ticks (4 each side) with size (words pick tracked-heavy or high-volume markets)\n/obp <market> — Pascal book (4 closest ticks each side; an event name shows every outcome)\n/obk <market> — Kalshi book (4 closest Yes ticks each side; an event name shows every outcome)\n/chart <market> [24h] — Yes candle chart (15m–90d; 6h, 7d, 1w; default 24h; words, slug, or URL). The message is the market name; the image includes the inside book\n/chartall <market> [24h] — every option on that event at 2¢ or more (same window). Options under 10¢ are labeled in a lower panel when a much higher option would squash them\n/volume <market> [24h] — traded volume (6h, 7d, 1w, 30d, 1y, or all; default 24h; 12.4k / 3.4m). 24h, 7d, 30d, and 1y are Polymarket's totals; other windows sum fills (1m–90d). Words, slug, or URL\n/rules <market> — resolution rules for that market (words, slug, or URL)\n/pos, /holders, /ob, /obp, /obk, /chart, /chartall, /volume, and /rules with no market reuse the last one (so /ob Aliens then /holders, /pos, /chart, /chartall, /volume, /rules, or /ob again). Replying to a message that names one market does the same. /other repeats that command for the other main outcome (highest Yes price in the event); reply to the message or send /other next. /alert 32 1000 and /pricewatch NO 3 do the same\n/alert <market> — watch Yes asks to take; then reply with price and min size (or /alert <market> 32 1000). /alert alone lists watches\n/unalert <market> — stop a price alert\n/pricewatch <market> <YES|NO> <cents> — ping when that side's midpoint moves by N cents, then re-anchor\n/unpricewatch <market> — stop a price watch\n/mute <market> — hide buy and sell alerts for every option on that event (a name, slug, or URL of one option is enough; /untrack is the same). /mute lists them. /unmute <market> shows that event again\n/muteword <word> — hide buy and sell alerts when the market name contains that word (/mute word <word> is the same). /muteword lists them. /unmuteword <word> shows those markets again\n/tracked — names of wallets being watched\n/add <wallet or name> — start watching (name looks up the current wallet id)\n/unadd <wallet or name> — stop watching that wallet id\n/update — pull origin/main from GitHub, rebuild, and restart\n/help", formatUSD(minUSD))
}

// MinSizeStatus is the reply after /minsize or a change.
func MinSizeStatus(minUSD float64) string {
	if minUSD <= 0 {
		return "Min size is off."
	}
	return fmt.Sprintf("Min size is %s.", formatUSD(minUSD))
}
