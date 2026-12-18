package panels

import "math"

const (
	// outrunScrollPerSec is how many line spacings of the Outrun grid pass per
	// second.
	outrunScrollPerSec = 0.55
	// cliampFPS is the rate the styles from cliamp count their frames at.
	cliampFPS = 20
	// spectrumBands is how many bands those styles split the spectrum into.
	spectrumBands = 10
)

// Motion is what the animated styles keep from one frame to the next. They
// move by real time, so they go as fast at any frame rate.
type Motion struct {
	style  VisualizerStyle
	played float64 // seconds
	bars   redSectorBars
	koi    yinYang
}

func NewMotion() *Motion {
	m := &Motion{}
	m.reset()
	return m
}

func (m *Motion) reset() {
	m.bars.reset()
	m.koi.reset()
}

// Step moves style on by dt seconds. While nothing is playing the bars fall
// and the ripples fade, but nothing goes forward.
func (m *Motion) Step(style VisualizerStyle, levels []byte, dt float64, playing bool) {
	if style != m.style {
		m.style = style
		m.reset()
	}
	if playing {
		m.played += dt
	}
	switch style {
	case VisualizerRedSector:
		m.bars.step(bandLevels(levels), dt)
	case VisualizerYinYang:
		m.koi.step(bandLevels(levels), dt, playing)
	}
}

// outrunScroll is how far the Outrun grid is between two lines, 0 to 1.
func (m *Motion) outrunScroll() float64 { return math.Mod(m.played*outrunScrollPerSec, 1) }

// frame is the time in frames of cliamp, with a fraction.
func (m *Motion) frame() float64 { return m.played * cliampFPS }

// bandLevels groups the levels in spectrumBands bands, 0 to 1.
func bandLevels(levels []byte) []float64 {
	bands := make([]float64, spectrumBands)
	for i := range bands {
		bands[i] = float64(groupLevel(levels, i, spectrumBands)) / 255
	}
	return bands
}
