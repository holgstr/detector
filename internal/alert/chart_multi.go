package alert

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/holgstr/detector/internal/polymarket"
)

const (
	chartAllW   = 1280
	chartGutter = 340
	lowPanelH   = 250
	labelGap    = 18
)

var chartPalette = []color.RGBA{
	{20, 110, 210, 255},
	{208, 56, 62, 255},
	{22, 150, 82, 255},
	{214, 132, 16, 255},
	{120, 70, 190, 255},
	{0, 140, 150, 255},
	{180, 50, 120, 255},
	{70, 90, 120, 255},
	{90, 140, 40, 255},
	{150, 90, 40, 255},
}

type paintedSeries struct {
	ChartSeries
	ink color.RGBA
}

// RenderMulti draws one line per option. When two or more finish under 10¢
// and another finishes at 20¢ or more, those cheap options are drawn again
// in a lower panel scaled to their own range. Labels that would land on the
// same row are stacked, with a leader back to the line.
func RenderMulti(r ChartReport, start, end int64) ([]byte, error) {
	if len(r.Series) == 0 {
		return nil, ErrNoPriceHistory
	}
	if end <= start {
		end = start + 60
	}
	painted := paintOrder(r.Series)
	low := chartNeedsLowPanel(painted)
	height := chartH
	if low {
		height = chartH + lowPanelH
	}
	img := image.NewRGBA(image.Rect(0, 0, chartAllW, height))
	bg := color.RGBA{248, 249, 251, 255}
	grid := color.RGBA{226, 230, 236, 255}
	label := color.RGBA{71, 78, 90, 255}
	fill(img, bg)

	left := 64
	right := chartAllW - chartGutter
	top := 28
	bottom := chartH - 46
	if low {
		bottom = chartH - 36
	}
	lo, hi := seriesRange(r.Series)
	renderPlot(img, painted, start, end, top, bottom, left, right, lo, hi, bg, grid, label, !low, !low)

	if low {
		drawText(img, left, chartH-22, "UNDER 10¢", label)
		lowTop := chartH + 8
		lowBottom := height - 46
		zoom := lowPanelHi(painted)
		var cheap []paintedSeries
		for _, s := range painted {
			if s.Last < chartLowPrice {
				cheap = append(cheap, s)
			}
		}
		renderPlot(img, cheap, start, end, lowTop, lowBottom, left, right, 0, zoom, bg, grid, label, true, true)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func chartNeedsLowPanel(ss []paintedSeries) bool {
	var cheap, tall int
	for _, s := range ss {
		if s.Last < chartLowPrice {
			cheap++
		}
		if s.Last >= chartLowSplit {
			tall++
		}
	}
	return cheap >= 2 && tall >= 1
}

func lowPanelHi(ss []paintedSeries) float64 {
	hi := 0.0
	for _, s := range ss {
		if s.Last >= chartLowPrice {
			continue
		}
		if s.Last > hi {
			hi = s.Last
		}
	}
	hi *= 1.35
	if hi < 0.04 {
		hi = 0.04
	}
	if hi > chartLowPrice+0.02 {
		hi = chartLowPrice + 0.02
	}
	return hi
}

func paintOrder(ss []ChartSeries) []paintedSeries {
	sorted := append([]ChartSeries(nil), ss...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Last == sorted[j].Last {
			return sorted[i].Name < sorted[j].Name
		}
		return sorted[i].Last > sorted[j].Last
	})
	out := make([]paintedSeries, len(sorted))
	for i, s := range sorted {
		out[i] = paintedSeries{ChartSeries: s, ink: chartPalette[i%len(chartPalette)]}
	}
	return out
}

func seriesRange(ss []ChartSeries) (float64, float64) {
	var cs []Candle
	for _, s := range ss {
		for _, p := range s.Points {
			cs = append(cs, Candle{Low: p.Price, High: p.Price})
		}
	}
	if len(cs) == 0 {
		return 0, 1
	}
	return candleRange(cs)
}

func renderPlot(img *image.RGBA, series []paintedSeries, start, end int64, top, bottom, left, right int, lo, hi float64, bg, grid, ink color.RGBA, showTime, labelAll bool) {
	plotH := bottom - top
	plotW := right - left
	if plotH < 1 {
		plotH = 1
	}
	if plotW < 1 {
		plotW = 1
	}
	if hi <= lo {
		hi = lo + 0.01
	}
	yOf := func(p float64) int {
		y := top + int((hi-p)/(hi-lo)*float64(plotH))
		if y < top {
			return top
		}
		if y > bottom {
			return bottom
		}
		return y
	}
	span := hi - lo
	for _, frac := range []float64{0, 0.25, 0.5, 0.75, 1} {
		price := lo + span*frac
		y := yOf(price)
		hline(img, left, right, y, grid)
		text := fmt.Sprintf("%.0f", price*100)
		if span < 0.15 {
			text = fmt.Sprintf("%.1f", price*100)
		}
		drawText(img, 6, y-6, text, ink)
	}
	vline(img, left, top, bottom, grid)
	hline(img, left, right, bottom, grid)

	// Lowest last-price first so a leading option stays visible on top.
	for i := len(series) - 1; i >= 0; i-- {
		drawSeriesLine(img, series[i], start, end, left, right, plotW, yOf, hi)
	}

	if showTime {
		drawTimeAxis(img, start, end, left, bottom, plotW, ink)
	}
	if labelAll {
		drawSeriesLabels(img, series, start, end, left, right, top, bottom, plotW, yOf, bg)
		return
	}
	var tall []paintedSeries
	for _, s := range series {
		if s.Last >= chartLowPrice {
			tall = append(tall, s)
		}
	}
	drawSeriesLabels(img, tall, start, end, left, right, top, bottom, plotW, yOf, bg)
}

func drawSeriesLine(img *image.RGBA, s paintedSeries, start, end int64, left, right, plotW int, yOf func(float64) int, hi float64) {
	var prevX, prevY int
	var has bool
	for _, p := range s.Points {
		if p.Time < start || p.Time > end {
			continue
		}
		if p.Price > hi {
			has = false
			continue
		}
		x := left + int(float64(p.Time-start)/float64(end-start)*float64(plotW))
		if x < left {
			x = left
		}
		if x > right {
			x = right
		}
		y := yOf(p.Price)
		if has {
			stroke(img, prevX, prevY, x, y, s.ink)
		} else {
			rect(img, x-1, y-1, x+1, y+1, s.ink)
		}
		prevX, prevY = x, y
		has = true
	}
}

func drawTimeAxis(img *image.RGBA, start, end int64, left, bottom, plotW int, ink color.RGBA) {
	loc := chartLocation()
	span := time.Duration(end-start) * time.Second
	fracs := []float64{0, 0.33, 0.66, 1}
	for i, frac := range fracs {
		ts := time.Unix(start+int64(float64(end-start)*frac), 0).In(loc)
		text := formatAxisTime(ts, span)
		x := left + int(frac*float64(plotW))
		if i == len(fracs)-1 {
			x -= textWidth(text)
		} else if i > 0 {
			x -= textWidth(text) / 2
		}
		if x < 4 {
			x = 4
		}
		drawText(img, x, bottom+12, text, ink)
	}
}

type seriesLabel struct {
	text string
	want int
	atX  int
	ink  color.RGBA
}

func drawSeriesLabels(img *image.RGBA, series []paintedSeries, start, end int64, left, right, top, bottom, plotW int, yOf func(float64) int, bg color.RGBA) {
	if len(series) == 0 {
		return
	}
	maxW := img.Bounds().Dx() - right - 36
	if maxW < 40 {
		return
	}
	labels := make([]seriesLabel, 0, len(series))
	for _, s := range series {
		pt, ok := lastInWindow(s.Points, start, end)
		if !ok {
			continue
		}
		x := left + int(float64(pt.Time-start)/float64(end-start)*float64(plotW))
		if x > right {
			x = right
		}
		labels = append(labels, seriesLabel{
			text: fitChartLabel(s.Name, s.Last, maxW),
			want: yOf(pt.Price) - 6,
			atX:  x,
			ink:  s.ink,
		})
	}
	if len(labels) == 0 {
		return
	}
	wants := make([]int, len(labels))
	for i, lb := range labels {
		wants[i] = lb.want
	}
	placed := placeLabels(wants, labelGap, top, bottom-14)
	for i, lb := range labels {
		y := placed[i]
		lx := right + 8
		if absInt(y-lb.want) > 2 {
			stroke(img, lb.atX, lb.want+6, lx-2, y+6, lb.ink)
		}
		rect(img, lx-1, y-1, lx+14+textWidth(lb.text), y+15, bg)
		rect(img, lx, y+2, lx+10, y+12, lb.ink)
		drawText(img, lx+14, y, lb.text, lb.ink)
	}
}

func lastInWindow(pts []polymarket.PricePoint, start, end int64) (polymarket.PricePoint, bool) {
	var last polymarket.PricePoint
	ok := false
	for _, p := range pts {
		if p.Time < start || p.Time > end {
			continue
		}
		last = p
		ok = true
	}
	return last, ok
}

func fitChartLabel(name string, price float64, maxW int) string {
	priceTxt := " " + formatChartCents(price)
	name = chartGlyphText(name)
	if name == "" {
		name = "YES"
	}
	if textWidth(name+priceTxt) <= maxW {
		return name + priceTxt
	}
	fields := strings.Fields(name)
	for len(fields) > 1 && textWidth(strings.Join(fields, " ")+priceTxt) > maxW {
		fields = fields[:len(fields)-1]
	}
	name = strings.Join(fields, " ")
	for textWidth(name+priceTxt) > maxW && len([]rune(name)) > 1 {
		r := []rune(name)
		name = strings.TrimSpace(string(r[:len(r)-1]))
	}
	return name + priceTxt
}

func chartGlyphText(s string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range strings.ToUpper(s) {
		if _, ok := glyphs[r]; !ok {
			r = ' '
		}
		if r == ' ' {
			if prevSpace || b.Len() == 0 {
				continue
			}
			prevSpace = true
			b.WriteRune(' ')
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func formatChartCents(p float64) string {
	c := p * 100
	if c >= 9.95 && math.Abs(c-math.Round(c)) < 0.05 {
		return fmt.Sprintf("%.0f¢", math.Round(c))
	}
	return fmt.Sprintf("%.1f¢", c)
}

// placeLabels spreads wanted y positions so each label is gap pixels apart,
// then pulls the stack back inside [minY, maxY].
func placeLabels(want []int, gap, minY, maxY int) []int {
	n := len(want)
	out := append([]int(nil), want...)
	if n == 0 || gap < 1 {
		return out
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool {
		if want[idx[a]] == want[idx[b]] {
			return idx[a] < idx[b]
		}
		return want[idx[a]] < want[idx[b]]
	})
	prev := minY - gap
	for _, i := range idx {
		y := out[i]
		if y < minY {
			y = minY
		}
		if y < prev+gap {
			y = prev + gap
		}
		out[i] = y
		prev = y
	}
	last := idx[n-1]
	if out[last] > maxY {
		out[last] = maxY
		for k := n - 2; k >= 0; k-- {
			i := idx[k]
			limit := out[idx[k+1]] - gap
			if out[i] > limit {
				out[i] = limit
			}
		}
	}
	for i := range out {
		if out[i] < minY {
			out[i] = minY
		}
		if out[i] > maxY {
			out[i] = maxY
		}
	}
	return out
}

func stroke(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx := absInt(x1 - x0)
	dy := -absInt(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		set(img, x0, y0, c)
		set(img, x0+1, y0, c)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
