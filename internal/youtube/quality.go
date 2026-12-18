package youtube

import (
	"slices"
	"strconv"
	"strings"
)

// Quality is the height of the frames, which are 16:9: the terminal scales
// them to the cells they are placed on, and other aspect ratios get black
// bars. A higher one is sharper, and sends more to the terminal: 2.8 MB a
// frame at 720p, 6.2 MB at 1080p.
type Quality int

const (
	// HD is the highest quality of Stream.Video.
	HD Quality = 720
	// FullHD is the one of Stream.FullHD, which not every video has.
	FullHD Quality = 1080
)

// Qualities are the ones a video plays at, from the lowest.
var Qualities = []Quality{360, 540, HD, FullHD}

// Size returns the width and height of the frames.
func (q Quality) Size() (w, h int) { return int(q) * 16 / 9, int(q) }

func (q Quality) String() string { return strconv.Itoa(int(q)) + "p" }

// QualityFor returns the lowest quality at least px pixels high, or highest
// when none up to it is.
func QualityFor(px int, highest Quality) Quality {
	for _, q := range Qualities {
		if int(q) >= px {
			return min(q, highest)
		}
	}
	return highest
}

// ParseQuality reads a quality written by String.
func ParseQuality(s string) (Quality, bool) {
	n, err := strconv.Atoi(strings.TrimSuffix(s, "p"))
	q := Quality(n)
	return q, err == nil && strings.HasSuffix(s, "p") && slices.Contains(Qualities, q)
}
