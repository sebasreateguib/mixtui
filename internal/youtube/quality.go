package youtube

import (
	"slices"
	"strconv"
	"strings"
)

// Quality is the height of the frames, which are 16:9: the terminal scales
// them to the cells they are placed on, and other aspect ratios get black
// bars. A higher one is sharper, and sends more to the terminal: 2.8 MB a
// frame at 720p.
type Quality int

// Qualities are the ones a video plays at, from the lowest.
var Qualities = []Quality{360, 540, 720}

// Size returns the width and height of the frames.
func (q Quality) Size() (w, h int) { return int(q) * 16 / 9, int(q) }

func (q Quality) String() string { return strconv.Itoa(int(q)) + "p" }

// QualityFor returns the lowest quality at least px pixels high, or the
// highest when none is.
func QualityFor(px int) Quality {
	for _, q := range Qualities {
		if int(q) >= px {
			return q
		}
	}
	return Qualities[len(Qualities)-1]
}

// ParseQuality reads a quality written by String.
func ParseQuality(s string) (Quality, bool) {
	n, err := strconv.Atoi(strings.TrimSuffix(s, "p"))
	q := Quality(n)
	return q, err == nil && strings.HasSuffix(s, "p") && slices.Contains(Qualities, q)
}
