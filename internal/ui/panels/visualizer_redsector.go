package panels

import (
	"math"

	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// RedSector is a wireframe equalizer ported from cliamp, after the vector part
// of the Red Sector Inc. RSI Megademo (Amiga, 1989). Five hollow bars on a
// common ground line tumble as a rigid body, in front of drifting stars. Faces
// turned away are not drawn, so a bar shows its front, one flank and its cap.

const (
	redSectorCount     = 5
	redSectorHalfWidth = 0.26
	redSectorHalfDepth = 0.26
	redSectorPitch     = 0.78  // between the centers of two bars
	redSectorGroundY   = -1.05 // the line the bars stand on
	redSectorMinHeight = 0.40
	redSectorMaxHeight = 2.30
	redSectorFocal     = 3.2
	redSectorCameraZ   = 6.0
	// How far the object drifts towards the viewer and back.
	redSectorZoomAmplitude = 1.5
	// A short panel widens the picture up to this, until it has these rows of
	// dots.
	redSectorMaxStretch  = 2.0
	redSectorComfortRows = 40

	// Radians per frame. The rates have nothing in common, so that a pose
	// takes long to come back.
	redSectorSpinY    = 0.105
	redSectorSpinX    = 0.073
	redSectorZoomRate = 0.011

	// How fast the ceiling and the floor of a bar close in, per frame, and the
	// narrowest span between them that still counts as movement.
	redSectorRelax   = 0.001
	redSectorMinSpan = 0.06

	// How much of its color a star keeps, and one star per how many dots.
	redSectorStarDim     = 0.6
	redSectorDotsPerStar = 130
	redSectorMinStars    = 6
	redSectorMaxStars    = 90

	// The four tiers of the stars are below the three of the bars, which win
	// the cells they share.
	redSectorStarTiers = 4
	redSectorMaxSteps  = 512 // dots of an edge, at most
)

// The corners of a bar, as signs from the center of its base, and its faces.
// These are wound so that the cross product of the first two edges points
// inwards.
var (
	redSectorCornerX   = [8]float64{-1, 1, 1, -1, -1, 1, 1, -1}
	redSectorCornerZ   = [8]float64{-1, -1, -1, -1, 1, 1, 1, 1}
	redSectorCornerTop = [8]bool{false, false, true, true, false, false, true, true}
	redSectorFaces     = [6][4]int{
		{0, 1, 2, 3}, // front
		{5, 4, 7, 6}, // back
		{0, 3, 7, 4}, // left
		{1, 5, 6, 2}, // right
		{3, 2, 6, 7}, // top
		{0, 4, 5, 1}, // bottom
	}
)

// redSectorBars are the heights of the bars. Each shows where its level is
// between its own recent ceiling and floor: a band moves only a little around
// its usual level, and would otherwise draw the shape of the mix, not the beat.
type redSectorBars struct {
	ceiling, floor, heights [redSectorCount]float64
}

func (b *redSectorBars) reset() {
	for i := range b.heights {
		// Wide open the wrong way: the first level pulls both onto it.
		b.ceiling[i], b.floor[i], b.heights[i] = 0, 1, redSectorMinHeight
	}
}

// step takes the bars to bands, two for each, in dt seconds: fast up and
// slowly down, so that a hit can be seen.
func (b *redSectorBars) step(bands []float64, dt float64) {
	frames := dt * cliampFPS
	for i := range b.heights {
		level := max(bands[2*i], bands[2*i+1])
		b.ceiling[i] = max(level, b.ceiling[i]-redSectorRelax*frames)
		b.floor[i] = min(level, b.floor[i]+redSectorRelax*frames)
		b.ceiling[i] = max(b.ceiling[i], b.floor[i]+redSectorMinSpan)

		norm := max(0, min(1, (level-b.floor[i])/(b.ceiling[i]-b.floor[i])))
		target := redSectorMinHeight + norm*(redSectorMaxHeight-redSectorMinHeight)
		rate := 0.28
		if target > b.heights[i] {
			rate = 0.75
		}
		b.heights[i] += (target - b.heights[i]) * (1 - math.Pow(1-rate, frames))
	}
}

// renderRedSector draws the bars and the stars at frame, see Motion.frame.
func renderRedSector(bars *redSectorBars, width, height int, frame float64) string {
	cv := newCanvas(width, height)
	grid := newTierGrid(width, height)
	if grid.w < 16 {
		return cv.String()
	}
	drawStars(grid, frame)
	bars.draw(grid, frame)
	grid.blit(cv, []string{
		theme.Label, dimHex(theme.Low), dimHex(theme.Mid), dimHex(theme.High),
		theme.Low, theme.Mid, theme.High,
	})
	return cv.String()
}

// dimHex is the darker twin of a color, for the stars.
func dimHex(c string) string { return gradient([]string{"#000000", c}, redSectorStarDim) }

func drawStars(g *tierGrid, frame float64) {
	count := clampInt(g.w*g.h/redSectorDotsPerStar, redSectorMinStars, redSectorMaxStars)
	for i := 1; i <= count; i++ {
		// Three speeds give the field some depth.
		speed := 0.10 + float64(i%3)*0.09
		x := math.Mod(starHash(i, 0)*float64(g.w)-frame*speed, float64(g.w))
		if x < 0 {
			x += float64(g.w)
		}
		tier := 1 + int(starHash(i, 2)*redSectorStarTiers)
		g.set(int(x), int(starHash(i, 1)*float64(g.h)), int8(tier))
	}
}

// starHash returns a value in [0, 1) for a coordinate of star i, as if at
// random: splitmix64's finalizer, which leaves no pattern between neighbors.
func starHash(i, slot int) float64 {
	x := uint64(i)*0x9E3779B97F4A7C15 + uint64(slot+1)*0xD1B54A32D192ED03
	x ^= x >> 30
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 27
	x *= 0x94D049BB133111EB
	x ^= x >> 31
	return float64(x>>11) / float64(uint64(1)<<53)
}

// redSectorView turns points of the model into the screen's.
type redSectorView struct {
	cosX, sinX, cosY, sinY, cameraZ float64
}

// place rotates a point around Y and then X, and projects it on the screen,
// before any scaling.
func (v redSectorView) place(x, y, z float64) (p [3]float64, sx, sy float64) {
	x1 := x*v.cosY + z*v.sinY
	z1 := -x*v.sinY + z*v.cosY
	p = [3]float64{x1, y*v.cosX - z1*v.sinX, y*v.sinX + z1*v.cosX}
	f := redSectorFocal / max(0.35, p[2]+v.cameraZ)
	return p, p[0] * f, p[1] * f
}

// faces reports whether the face with these first corners is turned towards
// the viewer.
func (v redSectorView) faces(a, b, c [3]float64) bool {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-b[0], c[1]-b[1], c[2]-b[2]
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	return nx*a[0]+ny*a[1]+nz*(a[2]+v.cameraZ) > 0
}

// fit returns the scale and the center that keep the object in w x h dots. It
// measures the bars at their highest, or a quiet picture would be blown up and
// the bars would not seem to move.
func (v redSectorView) fit(w, h int, frame float64) (fitX, fitY, centerX, centerY float64) {
	const hullX = float64(redSectorCount-1)/2*redSectorPitch + redSectorHalfWidth
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, x := range [2]float64{-hullX, hullX} {
		for _, y := range [2]float64{redSectorGroundY, redSectorGroundY + redSectorMaxHeight} {
			for _, z := range [2]float64{-redSectorHalfDepth, redSectorHalfDepth} {
				_, sx, sy := v.place(x, y, z)
				minX, maxX = min(minX, sx), max(maxX, sx)
				minY, maxY = min(minY, sy), max(maxY, sy)
			}
		}
	}
	zoom := 0.55 + 0.30*(0.5+0.5*math.Sin(frame*redSectorZoomRate))
	fitY = float64(h-1) / max(maxY-minY, 0.001) * zoom
	stretch := max(1, min(redSectorMaxStretch, redSectorComfortRows/float64(h)))
	fitX = min(fitY*stretch, float64(w-1)/max(maxX-minX, 0.001))
	return fitX, fitY, float64(w)/2 - (minX+maxX)/2*fitX, float64(h)/2 + (minY+maxY)/2*fitY
}

func (b *redSectorBars) draw(g *tierGrid, frame float64) {
	view := redSectorView{
		cosX: math.Cos(frame * redSectorSpinX), sinX: math.Sin(frame * redSectorSpinX),
		cosY: math.Cos(frame * redSectorSpinY), sinY: math.Sin(frame * redSectorSpinY),
		cameraZ: redSectorCameraZ + math.Sin(frame*redSectorZoomRate)*redSectorZoomAmplitude,
	}
	fitX, fitY, centerX, centerY := view.fit(g.w, g.h, frame)

	var points [8][3]float64
	var px, py [8]float64
	for bar, height := range b.heights {
		baseX := (float64(bar) - float64(redSectorCount-1)/2) * redSectorPitch
		for c := range points {
			y := redSectorGroundY
			if redSectorCornerTop[c] {
				y += height
			}
			p, sx, sy := view.place(baseX+redSectorCornerX[c]*redSectorHalfWidth, y, redSectorCornerZ[c]*redSectorHalfDepth)
			points[c], px[c], py[c] = p, centerX+sx*fitX, centerY-sy*fitY
		}
		for _, face := range redSectorFaces {
			if !view.faces(points[face[0]], points[face[1]], points[face[2]]) {
				continue
			}
			for e, from := range face {
				to := face[(e+1)%4]
				g.line(px[from], py[from], px[to], py[to], redSectorTier(height))
			}
		}
	}
}

// redSectorTier is the tier of a bar that tall.
func redSectorTier(height float64) int8 {
	switch f := (height - redSectorMinHeight) / (redSectorMaxHeight - redSectorMinHeight); {
	case f >= 0.6:
		return redSectorStarTiers + 3
	case f >= 0.3:
		return redSectorStarTiers + 2
	default:
		return redSectorStarTiers + 1
	}
}

// tierGrid is a grid of braille dots, 2x4 per cell, each with a tier above 0.
// A cell takes the color of the highest tier among its dots.
type tierGrid struct {
	w, h int
	dots []int8
}

func newTierGrid(cols, rows int) *tierGrid {
	w, h := max(0, cols)*2, max(0, rows)*4
	return &tierGrid{w: w, h: h, dots: make([]int8, w*h)}
}

func (g *tierGrid) set(x, y int, tier int8) {
	if x >= 0 && y >= 0 && x < g.w && y < g.h {
		g.dots[y*g.w+x] = max(g.dots[y*g.w+x], tier)
	}
}

func (g *tierGrid) line(x0, y0, x1, y1 float64, tier int8) {
	span := max(math.Abs(x1-x0), math.Abs(y1-y0))
	if math.IsNaN(span) || math.IsInf(span, 0) {
		return
	}
	steps := min(redSectorMaxSteps, int(span)+1)
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		g.set(int(math.Floor(x0+(x1-x0)*t+0.5)), int(math.Floor(y0+(y1-y0)*t+0.5)), tier)
	}
}

// blit draws the dots onto the canvas; colors[0] is for tier 1.
func (g *tierGrid) blit(cv *vcanvas, colors []string) {
	for cy := range cv.h {
		for cx := range cv.w {
			var tier int8
			for dy := range 4 {
				for dx := range 2 {
					tier = max(tier, g.dots[(cy*4+dy)*g.w+cx*2+dx])
				}
			}
			if tier == 0 {
				continue
			}
			for dy := range 4 {
				for dx := range 2 {
					if g.dots[(cy*4+dy)*g.w+cx*2+dx] > 0 {
						cv.setDot(cx*2+dx, cy*4+dy, colors[tier-1])
					}
				}
			}
		}
	}
}
