package panels

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

type VisualizerStyle string

const (
	VisualizerCava     VisualizerStyle = "Cava"
	VisualizerBarGraph VisualizerStyle = "BarGraph"
	VisualizerHeadUnit VisualizerStyle = "HeadUnit"
	VisualizerAnalogVU VisualizerStyle = "AnalogVu"
	VisualizerWinamp   VisualizerStyle = "Winamp"
	VisualizerOutrun   VisualizerStyle = "Outrun"
	VisualizerRackEQ   VisualizerStyle = "RackEq"

	VisualizerRedSector VisualizerStyle = "RedSector"
	VisualizerYinYang   VisualizerStyle = "YinYang"
)

var visualizerStyles = []VisualizerStyle{
	VisualizerCava,
	VisualizerBarGraph,
	VisualizerHeadUnit,
	VisualizerAnalogVU,
	VisualizerWinamp,
	VisualizerOutrun,
	VisualizerRackEQ,
	VisualizerRedSector,
	VisualizerYinYang,
}

func IsVisualizerStyle(style string) bool {
	for _, candidate := range visualizerStyles {
		if string(candidate) == style {
			return true
		}
	}
	return false
}

func NextVisualizerStyle(style string) VisualizerStyle {
	for i, candidate := range visualizerStyles {
		if string(candidate) == style {
			return visualizerStyles[(i+1)%len(visualizerStyles)]
		}
	}
	return visualizerStyles[1]
}

var eighthBlocks = []rune(" ▁▂▃▄▅▆▇█")

// renderVisualizer draws the Cava style: the same wide bars as the bar graph,
// in the theme's accent, using the whole height since it has no frequency
// labels.
func renderVisualizer(levels []byte, width, height, bars int) string {
	if height <= 0 || width <= 0 {
		return ""
	}
	accent := string(theme.Accent)
	return renderBars(levels, width, height, bars, false, func(int) string { return accent })
}

// vcell is one terminal cell of a canvas: a rune and its foreground colour
// ("" leaves the terminal default).
type vcell struct {
	r     rune
	c, bg string // bg "" leaves the terminal default
}

// vcanvas is a small grid the styles draw on, so each one can compose its own
// shapes instead of sharing one bar renderer.
type vcanvas struct {
	w, h  int
	cells [][]vcell
}

func newCanvas(w, h int) *vcanvas {
	cv := &vcanvas{w: w, h: h, cells: make([][]vcell, h)}
	for y := range cv.cells {
		cv.cells[y] = make([]vcell, w)
		for x := range cv.cells[y] {
			cv.cells[y][x] = vcell{r: ' '}
		}
	}
	return cv
}

func (cv *vcanvas) set(x, y int, r rune, color string) {
	if x < 0 || y < 0 || x >= cv.w || y >= cv.h {
		return
	}
	cv.cells[y][x] = vcell{r: r, c: color, bg: cv.cells[y][x].bg}
}

func (cv *vcanvas) text(x, y int, s string, color string) {
	for _, r := range s {
		cv.set(x, y, r, color)
		x++
	}
}

func (cv *vcanvas) String() string {
	rows := make([]string, cv.h)
	for y, row := range cv.cells {
		var sb strings.Builder
		for x := 0; x < len(row); {
			end := x
			run := make([]rune, 0, len(row)-x)
			for end < len(row) && row[end].c == row[x].c && row[end].bg == row[x].bg {
				run = append(run, row[end].r)
				end++
			}
			if row[x].c == "" && row[x].bg == "" {
				sb.WriteString(string(run))
			} else {
				style := lipgloss.NewStyle()
				if row[x].c != "" {
					style = style.Foreground(lipgloss.Color(row[x].c))
				}
				if row[x].bg != "" {
					style = style.Background(lipgloss.Color(row[x].bg))
				}
				sb.WriteString(style.Render(string(run)))
			}
			x = end
		}
		rows[y] = sb.String()
	}
	return strings.Join(rows, "\n")
}

func clampInt(v, lo, hi int) int { return max(lo, min(v, hi)) }

// levelAt picks the level of bar i out of n, spreading the levels evenly.
func levelAt(levels []byte, i, n int) int {
	if len(levels) == 0 || n <= 0 {
		return 0
	}
	return int(levels[clampInt(i*len(levels)/n, 0, len(levels)-1)])
}

// groupLevel is the loudest level among the bars that fall into group i of n.
func groupLevel(levels []byte, i, n int) int {
	if len(levels) == 0 || n <= 0 {
		return 0
	}
	lo := clampInt(i*len(levels)/n, 0, len(levels)-1)
	hi := clampInt((i+1)*len(levels)/n, lo+1, len(levels))
	peak := 0
	for _, l := range levels[lo:hi] {
		peak = max(peak, int(l))
	}
	return peak
}

// smoothAt interpolates between neighbouring levels so a silhouette across
// w columns has no steps.
func smoothAt(levels []byte, x, w int) int {
	switch len(levels) {
	case 0:
		return 0
	case 1:
		return int(levels[0])
	}
	pos := float64(x) * float64(len(levels)-1) / float64(max(1, w-1))
	lo := clampInt(int(pos), 0, len(levels)-1)
	hi := min(lo+1, len(levels)-1)
	f := pos - float64(lo)
	return int(float64(levels[lo])*(1-f) + float64(levels[hi])*f + 0.5)
}

// meanLevel is the average level of levels[from:to].
func meanLevel(levels []byte, from, to int) int {
	from, to = clampInt(from, 0, len(levels)), clampInt(to, 0, len(levels))
	if to <= from {
		return 0
	}
	sum := 0
	for _, l := range levels[from:to] {
		sum += int(l)
	}
	return sum / (to - from)
}

// ramp picks from a palette ordered bottom to top, where y is a row counted
// from the top of a drawing height rows tall.
func ramp(palette []string, y, height int) string {
	fromBottom := height - 1 - y
	return palette[clampInt(fromBottom*len(palette)/max(1, height), 0, len(palette)-1)]
}

// drawBars draws vertical bars with eighth-block precision into the region
// (x0, y0, w, h), centred, and returns how many it drew.
func drawBars(cv *vcanvas, x0, y0, w, h int, levels []byte, barW, gap int, colorOf func(i, y, level int) string) int {
	n := (w + gap) / (barW + gap)
	if n <= 0 || h <= 0 {
		return 0
	}
	off := (w - (n*(barW+gap) - gap)) / 2
	for i := range n {
		level := levelAt(levels, i, n)
		units := level * h * 8 / 255
		for y := range h {
			blk := eighthBlocks[clampInt(units-(h-1-y)*8, 0, 8)]
			if blk == ' ' {
				continue
			}
			for k := range barW {
				cv.set(x0+off+i*(barW+gap)+k, y0+y, blk, colorOf(i, y, level))
			}
		}
	}
	return n
}

// freqLabel names the frequency at the centre of bar i of n, assuming cava's
// default log-spaced range of 50 Hz to 10 kHz.
func freqLabel(i, n int) string {
	hz := 50 * math.Pow(200, (float64(i)+0.5)/float64(n))
	if hz < 1000 {
		return strconv.Itoa(int(hz/5+0.5) * 5)
	}
	k := strconv.FormatFloat(hz/1000, 'f', 1, 64)
	return strings.TrimSuffix(k, ".0") + "k"
}

// renderBarGraph draws a bar chart: wide bars coloured by how loud they are
// (see theme.Spectrum), with the frequency of each underneath.
func renderBarGraph(levels []byte, width, height, bars int) string {
	return renderBars(levels, width, height, bars, true, func(level int) string {
		return gradient(theme.Spectrum, float64(level)/255)
	})
}

const wideBarW, wideBarGap = 4, 1

// wideBars is how many wide bars fit in width cells.
func wideBars(width int) int { return (width + wideBarGap) / (wideBarW + wideBarGap) }

// WideBars returns how many wide bars the Cava and bar graph styles draw in a
// visualizer panel of that width.
func WideBars(width int) int {
	inner, _ := visualizerInnerSize(width, 0)
	return max(0, wideBars(inner))
}

// renderBars draws wide bars (4 cells, 1 apart, centred) with eighth-block
// tops, each the loudest of the levels that fall into it and coloured by
// colorOf(level). With labels, the last row names the frequency of each bar;
// without, the bars use the whole height.
//
// bars, when above 0, is how many to draw whatever the width: they stretch
// or shrink to fill it. A panel growing or shrinking keeps the same bars, each
// on the same frequencies, instead of laying them out again at every size.
func renderBars(levels []byte, width, height, bars int, labels bool, colorOf func(level int) string) string {
	cv := newCanvas(width, height)
	const barW, gap = wideBarW, wideBarGap
	n := wideBars(width)
	if bars > 0 && bars != n {
		return renderStretchedBars(cv, levels, bars, labels, colorOf)
	}
	if n < 1 || labels && height < 3 {
		// Too narrow for wide bars, or no room for labels: plain bars.
		drawBars(cv, 0, 0, width, height, levels, 3, 1, func(_, _, level int) string {
			return colorOf(level)
		})
		return cv.String()
	}
	off := (width - (n*(barW+gap) - gap)) / 2
	barsH := height
	if labels {
		barsH-- // the last row is for the frequencies
	}
	for i := range n {
		level := groupLevel(levels, i, n)
		color := colorOf(level)
		x0 := off + i*(barW+gap)
		units := level * barsH * 8 / 255
		for y := range barsH {
			blk := eighthBlocks[clampInt(units-(barsH-1-y)*8, 0, 8)]
			for k := range barW {
				cv.set(x0+k, y, blk, color)
			}
		}
		if labels {
			freq := freqLabel(i, n)
			cv.text(x0+(barW-len(freq))/2, height-1, freq, theme.Label)
		}
	}
	return cv.String()
}

// renderStretchedBars draws n bars across the canvas, each as wide as its
// share of it, 1 cell apart while they have room for it.
func renderStretchedBars(cv *vcanvas, levels []byte, n int, labels bool, colorOf func(level int) string) string {
	width, height := cv.w, cv.h
	labels = labels && height >= 3
	barsH := height
	if labels {
		barsH--
	}
	slot := float64(width+wideBarGap) / float64(n)
	gap := 0
	if slot >= 3 {
		gap = wideBarGap
	}
	for i := range n {
		x0, x1 := int(float64(i)*slot), int(float64(i+1)*slot)-gap
		if x1 <= x0 {
			x1 = x0 + 1
		}
		level := groupLevel(levels, i, n)
		color := colorOf(level)
		units := level * barsH * 8 / 255
		for y := range barsH {
			blk := eighthBlocks[clampInt(units-(barsH-1-y)*8, 0, 8)]
			for x := x0; x < x1; x++ {
				cv.set(x, y, blk, color)
			}
		}
		if freq := freqLabel(i, n); labels && x1-x0 >= len(freq) {
			cv.text(x0+(x1-x0-len(freq))/2, height-1, freq, theme.Label)
		}
	}
	return cv.String()
}

// renderHeadUnit draws a car-stereo spectrum: a dense smooth skyline mirrored
// around a centre line, under a station header.
func renderHeadUnit(levels []byte, width, height int) string {
	cv := newCanvas(width, height)
	palette, axisColor := []string{"#56F08A", "#C7F464", "#F4D35E"}, "#2F5D41"
	if theme.Base != "" {
		accent := string(theme.Accent)
		// Lighter shades of it: some accents turn gray on the way to Mid.
		palette = []string{accent, blend(accent, theme.Ink.Dark, 0.35), blend(accent, theme.Ink.Dark, 0.7)}
		axisColor = blend(theme.Base, accent, 0.35)
	}
	cv.text(max(0, (width-len("FM 98.5 ▪ SPECTRUM ▪ AUTO"))/2), 0, "FM 98.5 ▪ SPECTRUM ▪ AUTO", palette[0])
	body := height - 1
	if body <= 0 {
		return cv.String()
	}
	half := body / 2
	axis := 1 + half // first row below the upper half
	if half == 0 {
		// A single row cannot mirror: draw plain smooth columns.
		for x := range width {
			cv.set(x, 1, eighthBlocks[clampInt(smoothAt(levels, x, width)*8/255, 0, 8)], palette[0])
		}
		return cv.String()
	}
	if body%2 == 1 {
		for x := range width {
			cv.set(x, axis, '─', axisColor)
		}
		axis++
	}
	for x := range width {
		units := smoothAt(levels, x, width) * half * 8 / 255
		for k := range half {
			color := palette[clampInt(k*len(palette)/half, 0, len(palette)-1)]
			rest := units - k*8
			if blk := eighthBlocks[clampInt(rest, 0, 8)]; blk != ' ' {
				cv.set(x, 1+half-1-k, blk, color) // grows up from the axis
			}
			switch {
			case rest >= 8:
				cv.set(x, axis+k, '█', color) // and down
			case rest >= 4:
				cv.set(x, axis+k, '▀', color)
			case rest >= 1:
				cv.set(x, axis+k, '▔', color)
			}
		}
	}
	return cv.String()
}

// renderAnalogVU draws two needle meters (low and high bands as L and R) over
// a dB scale, with a red zone at the top of the range.
func renderAnalogVU(levels []byte, width, height int) string {
	cv := newCanvas(width, height)
	const trackX = 3
	trackW := width - trackX - 1
	if trackW < 8 {
		return cv.String()
	}
	amber, dim, red, redDim := "#F6C453", "#3F3F46", "#F04438", "#7F1D1D"
	ruler, legend := "#A1A1AA", "#71717A"
	if theme.Base != "" {
		amber, dim = string(theme.Accent), blend(theme.Base, theme.Label, 0.4)
		red, redDim = theme.High, blend(theme.Base, theme.High, 0.45)
		ruler, legend = theme.Label, theme.Label
	}
	zone := trackW * 3 / 4

	// Scale ruler across the top.
	for i := range trackW {
		ch, color := '─', ruler
		if i%(max(2, trackW/8)) == 0 {
			ch = '┬'
		}
		if i >= zone {
			color = red
		}
		cv.set(trackX+i, 0, ch, color)
	}

	avail := height - 2
	channels := []struct {
		name  string
		level int
	}{
		{"L", meanLevel(levels, 0, (len(levels)+1)/2)},
		{"R", meanLevel(levels, len(levels)/2, len(levels))},
	}
	rows := max(1, avail/2)
	if avail < 2 {
		channels = channels[:1]
	}
	y := 1
	for c, ch := range channels {
		needle := clampInt(min(255, ch.level*3/2)*(trackW-1)/255, 0, trackW-1)
		for r := range rows {
			if y >= height-1 {
				break
			}
			if r == rows/2 {
				cv.text(0, y, ch.name, amber)
			}
			for i := range trackW {
				switch {
				case i == needle:
					cv.set(trackX+i, y, '┃', amber)
				case i >= zone:
					cv.set(trackX+i, y, '·', redDim)
				default:
					cv.set(trackX+i, y, '·', dim)
				}
			}
			y++
		}
		if c == 0 && avail-2*rows > 0 {
			y++ // spare row between the meters
		}
	}

	// dB legend along the bottom.
	marks := []struct {
		frac  float64
		label string
	}{{0, "-20"}, {0.3, "-10"}, {0.5, "-7"}, {0.65, "-5"}, {0.8, "-3"}, {0.92, "0"}, {1, "+3"}}
	if trackW < 40 {
		marks = []struct {
			frac  float64
			label string
		}{{0, "-20"}, {0.5, "-7"}, {0.92, "0"}}
	}
	next := trackX
	for _, m := range marks {
		x := clampInt(trackX+int(m.frac*float64(trackW-1))-len(m.label)/2, trackX, width-len(m.label))
		if x < next {
			continue
		}
		color := legend
		if m.frac >= 0.75 {
			color = red
		}
		cv.text(x, height-1, m.label, color)
		next = x + len(m.label) + 1
	}
	return cv.String()
}

// renderWinamp draws the classic pixel spectrum: narrow bars made of whole
// cells, green to red from the bottom, each topped by a floating cap.
func renderWinamp(levels []byte, width, height int) string {
	palette, capColor := []string{"#38E25D", "#B6E43A", "#F8E83C", "#F04438"}, "#E5E7EB"
	if theme.Base != "" {
		palette, capColor = meterPalette(), theme.Ink.Dark
	}
	cv := newCanvas(width, height)
	const barW, gap = 2, 1
	n := (width + gap) / (barW + gap)
	off := (width - (n*(barW+gap) - gap)) / 2
	for i := range n {
		lit := (levelAt(levels, i, n)*height + 254) / 255
		for r := range lit {
			y := height - 1 - r
			for k := range barW {
				cv.set(off+i*(barW+gap)+k, y, '█', ramp(palette, y, height))
			}
		}
		if lit == 0 {
			continue
		}
		capY, capCh := height-1-lit, '▔'
		if capY < 0 {
			capY, capCh = 0, '▀'
		}
		for k := range barW {
			cv.set(off+i*(barW+gap)+k, capY, capCh, capColor)
		}
	}
	return cv.String()
}

// setDot lights one braille dot, in a grid of 2x4 dots per cell. It leaves
// cells that already hold something else alone.
func (cv *vcanvas) setDot(px, py int, color string) {
	x, y := px/2, py/4
	if px < 0 || py < 0 || x >= cv.w || y >= cv.h {
		return
	}
	cur := cv.cells[y][x].r
	if cur != ' ' && (cur < 0x2800 || cur > 0x28FF) {
		return
	}
	if cur == ' ' {
		cur = 0x2800
	}
	bit := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}[py%4][px%2]
	cv.cells[y][x] = vcell{r: cur | bit, c: color}
}

// dotLine draws a straight line between two dot positions.
func (cv *vcanvas) dotLine(x0, y0, x1, y1 int, color string) {
	dx, dy := x1-x0, y1-y0
	steps := max(abs(dx), abs(dy))
	if steps == 0 {
		cv.setDot(x0, y0, color)
		return
	}
	for i := 0; i <= steps; i++ {
		cv.setDot(x0+dx*i/steps, y0+dy*i/steps, color)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// gradient blends between hex colours: f=0 gives stops[0], f=1 the last.
func gradient(stops []string, f float64) string {
	f = max(0, min(1, f)) * float64(len(stops)-1)
	i := min(int(f), len(stops)-2)
	t := f - float64(i)
	channel := func(c string, shift int) float64 {
		var v int
		for _, d := range c[1+shift : 3+shift] {
			v = v*16 + strings.IndexRune("0123456789abcdef", d|0x20)
		}
		return float64(v)
	}
	out := []byte{'#'}
	for _, shift := range []int{0, 2, 4} {
		v := int(channel(stops[i], shift)*(1-t) + channel(stops[i+1], shift)*t + 0.5)
		out = append(out, "0123456789ABCDEF"[v/16], "0123456789ABCDEF"[v%16])
	}
	return string(out)
}

// renderOutrun draws a synthwave scene, ported from spotatui's Outrun: a
// striped sunset sun whose cut-outs widen with the bass, the spectrum as a
// neon mountain skyline in front of it, and a magenta perspective grid
// scrolling toward the viewer.
func renderOutrun(levels []byte, width, height int, scroll float64) string {
	var (
		skyTop    = rgb{22, 6, 40}
		skyBottom = rgb{110, 24, 96}
		ground    = rgb{10, 4, 22}
		mountain  = rgb{12, 4, 28}
		neon      = rgb{0, 240, 255}
		neonDim   = rgb{0, 150, 210}
		grid      = rgb{255, 40, 200}
		gridFar   = rgb{190, 30, 160}
		horizon   = rgb{255, 90, 220}
		sunTop    = rgb{255, 236, 110}
		sunBottom = rgb{255, 50, 150}
	)
	if theme.Base != "" { // the same scene, at dusk in the theme
		accent := string(theme.Accent)
		skyTop, skyBottom = hexRGB(theme.Base), hexRGB(blend(theme.Base, theme.High, 0.4))
		ground = hexRGB(blend("#000000", theme.Base, 0.6))
		mountain = hexRGB(blend("#000000", theme.Base, 0.7))
		neon, neonDim = hexRGB(accent), hexRGB(blend(theme.Base, accent, 0.65))
		grid, gridFar = hexRGB(theme.High), hexRGB(blend(theme.Base, theme.High, 0.7))
		horizon = hexRGB(blend(theme.High, theme.Ink.Dark, 0.3))
		sunTop, sunBottom = hexRGB(theme.Mid), hexRGB(theme.High)
	}
	const ridgePoints = 48

	cv := newCanvas(width, height)
	horizonRow := (height*17 + 15) / 30
	for y := range height {
		color := ground
		if y < horizonRow {
			color = lerpRGB(skyTop, skyBottom, float64(y)/float64(horizonRow))
		}
		for x := range width {
			cv.cells[y][x] = vcell{r: ' ', c: color.hex(), bg: color.hex()}
		}
	}

	mono := make([]float64, len(levels))
	for i, l := range levels {
		mono[i] = float64(l) / 255
	}
	phase := math.Mod(scroll, 1)
	bass := 0.0
	for _, v := range mono[:min(3, len(mono))] {
		bass = max(bass, v)
	}

	dots := newDotGrid(width, height)
	cw, ch := float64(dots.w), float64(dots.h)
	hz := float64(horizonRow) * 4

	// The sun: a disc with horizontal cut-outs in its lower half, thicker
	// toward the horizon, widening with the bass.
	sx, sy, sr := cw*0.5, hz-4, hz*0.68
	for y := max(sy-sr, 0); y <= sy; y++ {
		depth := (y - (sy - sr)) / sr
		cut := false
		if depth > 0.45 {
			gap := 1 + int((depth-0.45)/0.55*4+bass*2)
			d := (int(sy) - int(y)) % 7
			if d < 0 {
				d += 7
			}
			cut = d < gap
		}
		if !cut {
			half := math.Sqrt(max(0, sr*sr-(y-sy)*(y-sy)))
			dots.rect(sx-half, y, sx+half, y+1, lerpRGB(sunTop, sunBottom, depth))
		}
	}

	// The skyline: the spectrum as a ridge, everything below it erased so the
	// sun sets behind it, with a two-dot neon rim.
	ridge := resample(mono, ridgePoints)
	ridgeHeight := hz * 0.44
	topAt := func(x float64) float64 {
		pos := x / max(cw-1, 1) * (ridgePoints - 1)
		i := min(int(math.Floor(pos)), ridgePoints-2)
		f := pos - float64(i)
		v := ridge[i]*(1-f) + ridge[i+1]*f
		return hz - 1 - v*ridgeHeight
	}
	for x := range dots.w {
		top := topAt(float64(x))
		for y := top + 2; y < hz; y++ {
			dots.clear(float64(x), y)
		}
		dots.set(float64(x), top, neon)
		dots.set(float64(x), top+1, neonDim)
	}

	// The grid: lines running to a vanishing point on the horizon (kept clear
	// of the horizon itself), the horizon line, and cross lines spaced like a
	// ground plane, scrolling toward the viewer.
	vx := cw / 2
	far, near := cw*9/232, cw*62/232
	if start := hz + 7; ch-1-hz > 7 {
		t := (start - hz) / (ch - 1 - hz)
		for i := -9; i <= 9; i++ {
			xFar, xNear := vx+float64(i)*far, vx+float64(i)*near
			dots.line(xFar+(xNear-xFar)*t, start, xNear, ch-1, grid)
		}
	}
	dots.rect(0, hz, cw, hz+1, horizon)
	for k := range 8 {
		z := 1.25 * math.Pow(1.65, float64(k)-phase)
		if z < 1 {
			continue
		}
		y := hz + (ch-hz)/z
		// Lines bunched against the horizon read as noise at dot resolution.
		if y-hz < 6 {
			break
		}
		color := gridFar
		if z < 3 {
			color = grid
		}
		dots.rect(0, y, cw, y+1, color)
	}
	dots.blit(cv)

	// Mountains: their cells take a near-black background against the sky.
	for cx := range width {
		for row := int(topAt(float64(cx*2))/4) + 1; row < horizonRow; row++ {
			if row >= 0 {
				cv.cells[row][cx].bg = mountain.hex()
			}
		}
	}

	if height > 1 {
		cv.text(2, 1, "O U T R U N", neon.hex())
	}
	return cv.String()
}

type rgb [3]uint8

func (c rgb) hex() string { return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2]) }

// hexRGB reads a #RRGGBB color.
func hexRGB(hex string) rgb {
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	return rgb{uint8(v >> 16), uint8(v >> 8), uint8(v)}
}

// blend is the color p of the way from one to another, both in hex.
func blend(from, to string, p float64) string { return gradient([]string{from, to}, p) }

// meterPalette is the theme's colors for a meter in four steps, from quiet to
// loud.
func meterPalette() []string {
	return []string{theme.Low, blend(theme.Low, theme.Mid, 0.5), theme.Mid, theme.High}
}

func lerpRGB(a, b rgb, t float64) rgb {
	t = max(0, min(1, t))
	var out rgb
	for i := range out {
		out[i] = uint8(math.Round(float64(a[i]) + (float64(b[i])-float64(a[i]))*t))
	}
	return out
}

// resample linearly resamples values onto target points.
func resample(values []float64, target int) []float64 {
	out := make([]float64, target)
	switch {
	case target == 0 || len(values) == 0:
		return out
	case len(values) == 1 || target == 1:
		for i := range out {
			out[i] = values[0]
		}
		return out
	}
	scale := float64(len(values)-1) / float64(target-1)
	for i := range out {
		pos := float64(i) * scale
		idx := int(pos)
		frac := pos - float64(idx)
		if idx+1 < len(values) {
			out[i] = values[idx]*(1-frac) + values[idx+1]*frac
		} else {
			out[i] = values[min(idx, len(values)-1)]
		}
	}
	return out
}

// dotGrid is a braille dot canvas, 2x4 dots per cell, where each dot keeps
// its own colour; a cell takes the colour most of its dots have.
type dotGrid struct {
	w, h int
	dots []rgb
	on   []bool
}

func newDotGrid(cols, rows int) *dotGrid {
	w, h := max(0, cols)*2, max(0, rows)*4
	return &dotGrid{w: w, h: h, dots: make([]rgb, w*h), on: make([]bool, w*h)}
}

// set lights the dot nearest (x, y); off-canvas points are ignored.
func (d *dotGrid) set(x, y float64, c rgb) {
	x, y = math.Round(x), math.Round(y)
	if x >= 0 && y >= 0 && int(x) < d.w && int(y) < d.h {
		i := int(y)*d.w + int(x)
		d.dots[i], d.on[i] = c, true
	}
}

func (d *dotGrid) clear(x, y float64) {
	x, y = math.Round(x), math.Round(y)
	if x >= 0 && y >= 0 && int(x) < d.w && int(y) < d.h {
		d.on[int(y)*d.w+int(x)] = false
	}
}

func (d *dotGrid) line(x0, y0, x1, y1 float64, c rgb) {
	steps := int(max(1, math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0)))))
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		d.set(x0+(x1-x0)*t, y0+(y1-y0)*t, c)
	}
}

func (d *dotGrid) rect(x0, y0, x1, y1 float64, c rgb) {
	for y := math.Round(y0); y < math.Round(y1); y++ {
		for x := math.Round(x0); x < math.Round(x1); x++ {
			d.set(x, y, c)
		}
	}
}

// blit draws the dots onto the canvas, keeping each cell's background; cells
// with no dots are left as they are.
func (d *dotGrid) blit(cv *vcanvas) {
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	type count struct {
		c rgb
		n int
	}
	for cy := 0; cy < min(cv.h, d.h/4); cy++ {
		for cx := 0; cx < min(cv.w, d.w/2); cx++ {
			var glyph rune
			var counts [8]count
			seen := 0
			for dx := range 2 {
				for dy := range 4 {
					i := (cy*4+dy)*d.w + cx*2 + dx
					if !d.on[i] {
						continue
					}
					glyph |= bits[dx][dy]
					j := 0
					for j < seen && counts[j].c != d.dots[i] {
						j++
					}
					if j == seen {
						counts[j] = count{c: d.dots[i]}
						seen++
					}
					counts[j].n++
				}
			}
			if seen == 0 {
				continue
			}
			// Most dots wins; ties go to the brighter colour.
			best := counts[0]
			for _, k := range counts[1:seen] {
				bright := func(c rgb) int { return int(c[0]) + int(c[1]) + int(c[2]) }
				if k.n > best.n || (k.n == best.n && bright(k.c) > bright(best.c)) {
					best = k
				}
			}
			cell := &cv.cells[cy][cx]
			cell.r, cell.c = 0x2800+glyph, best.c.hex()
		}
	}
}

// renderRackEQ draws a rack graphic equaliser: a few fat channels of LED
// segments with unlit segments left visible, and frequency labels.
func renderRackEQ(levels []byte, width, height int) string {
	cv := newCanvas(width, height)
	segs := height
	if height >= 6 {
		segs = height - 1
	}
	n := clampInt((width+1)/6, 1, 10)
	chW := max(1, (width+1)/n-1)
	off := (width - (n*(chW+1) - 1)) / 2
	palette := []string{"#3BE477", "#C8E83E", "#FFB52E", "#FF4B3E"}
	unlit, legend := "#26262E", "#71717A"
	if theme.Base != "" {
		palette = meterPalette()
		unlit, legend = blend(theme.Base, theme.Label, 0.2), theme.Label
	}
	labels := []string{"31", "62", "125", "250", "500", "1k", "2k", "4k", "8k", "16k"}
	for i := range n {
		lit := (groupLevel(levels, i, n)*segs + 254) / 255
		x0 := off + i*(chW+1)
		for s := range segs {
			y := segs - 1 - s
			color, ch := unlit, '▄'
			if s < lit {
				color = palette[clampInt(s*len(palette)/segs, 0, len(palette)-1)]
			}
			for k := range chW {
				cv.set(x0+k, y, ch, color)
			}
		}
		if segs < height {
			label := labels[i*len(labels)/n]
			if len(label) > chW {
				label = label[:chW]
			}
			cv.text(x0+(chW-len(label))/2, height-1, label, legend)
		}
	}
	return cv.String()
}

// visualizerInnerSize returns the drawing area of a visualizer panel.
func visualizerInnerSize(width, height int) (int, int) {
	return width - 4, height - 2
}

// VisualizerBars returns how many bars fit in a visualizer panel of that width.
func VisualizerBars(width int) int {
	inner, _ := visualizerInnerSize(width, 0)
	return (inner + 1) / 2
}

// renderStyle draws one style into a width x height area. motion is where the
// animated styles are. bars, when above 0, is how many wide bars the Cava and
// bar graph styles draw, see renderBars.
func renderStyle(style VisualizerStyle, levels []byte, width, height int, motion *Motion, bars int) string {
	switch style {
	case VisualizerBarGraph:
		return renderBarGraph(levels, width, height, bars)
	case VisualizerHeadUnit:
		return renderHeadUnit(levels, width, height)
	case VisualizerWinamp:
		return renderWinamp(levels, width, height)
	case VisualizerOutrun:
		return renderOutrun(levels, width, height, motion.outrunScroll())
	case VisualizerAnalogVU:
		return renderAnalogVU(levels, width, height)
	case VisualizerRackEQ:
		return renderRackEQ(levels, width, height)
	case VisualizerRedSector:
		return renderRedSector(&motion.bars, width, height, motion.frame())
	case VisualizerYinYang:
		return motion.koi.render(width, height)
	default:
		return renderVisualizer(levels, width, height, bars)
	}
}

// RenderVisualizerPanel draws the selected style, or notice in its place.
//
// bars, when above 0, keeps the count of wide bars while the panel changes
// size, see renderBars.
func RenderVisualizerPanel(width, height int, levels []byte, notice string, style VisualizerStyle, motion *Motion, full bool, bars int) string {
	if !IsVisualizerStyle(string(style)) {
		style = VisualizerCava
	}
	frame := Frame{Title: "Visualizer", Info: string(style), Footer: "v next · z full screen"}
	if full {
		frame.Footer = "v next · z/esc back"
	}
	innerWidth, innerHeight := visualizerInnerSize(width, height)
	if innerWidth < 1 || innerHeight < 1 || notice != "" {
		return frame.Render(width, height, message(notice, width-2, innerHeight))
	}
	if style == VisualizerOutrun {
		// It paints its own background, which goes from border to border.
		return frame.Render(width, height, strings.Split(renderStyle(style, levels, width-2, innerHeight, motion, bars), "\n"))
	}
	lines := strings.Split(renderStyle(style, levels, innerWidth, innerHeight, motion, bars), "\n")
	for i, l := range lines {
		lines[i] = " " + l
	}
	return frame.Render(width, height, lines)
}
