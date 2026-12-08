// Package lyrics finds the lyrics of a song on LRCLIB (https://lrclib.net),
// and reads the timed LRC format its synced lyrics come in.
package lyrics

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Line is a line of synced lyrics, sung from Time on. An empty Text is a
// pause in the singing.
type Line struct {
	Time time.Duration
	Text string
}

// Lyrics are the words of a song: synced to it when Synced has lines, or
// only the plain text.
type Lyrics struct {
	Synced       []Line   // sorted by time
	Plain        []string // the lines, also set when Synced is
	Instrumental bool     // the song has no words
	Source       string   // where they come from, as shown to the user
}

// Found reports whether there is anything to show.
func (l Lyrics) Found() bool {
	return l.Instrumental || len(l.Synced) > 0 || len(l.Plain) > 0
}

var (
	// timeTag is [mm:ss], [mm:ss.xx] or [mm:ss:xx], at the start of a line.
	timeTag = regexp.MustCompile(`^\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	// offsetTag moves every line, by milliseconds: positive is earlier.
	offsetTag = regexp.MustCompile(`^\[offset:\s*([+-]?\d+)\s*\]`)
	// wordTag is the time of a word in enhanced LRC, <mm:ss.xx>.
	wordTag = regexp.MustCompile(`<\d+:\d{1,2}(?:[.:]\d{1,3})?>`)
)

// ParseLRC reads lyrics in the LRC format: lines that start with one or more
// [mm:ss.xx] times. Lines without a time, such as the [ar:...] tags, are left
// out. The lines are sorted by time.
func ParseLRC(s string) []Line {
	var lines []Line
	var offset time.Duration
	for _, raw := range strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n") {
		rest := strings.TrimSpace(raw)
		if m := offsetTag.FindStringSubmatch(rest); m != nil {
			ms, _ := strconv.Atoi(m[1])
			offset = time.Duration(ms) * time.Millisecond
			continue
		}
		var times []time.Duration
		for {
			m := timeTag.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			times = append(times, tagTime(m[1], m[2], m[3]))
			rest = rest[len(m[0]):]
		}
		if len(times) == 0 {
			continue
		}
		text := strings.TrimSpace(wordTag.ReplaceAllString(rest, ""))
		text = strings.Join(strings.Fields(text), " ")
		for _, t := range times {
			lines = append(lines, Line{Time: t, Text: text})
		}
	}
	for i := range lines {
		lines[i].Time = max(0, lines[i].Time-offset)
	}
	// Stable: lines with the same time keep their order.
	slices.SortStableFunc(lines, func(a, b Line) int {
		switch {
		case a.Time < b.Time:
			return -1
		case a.Time > b.Time:
			return 1
		}
		return 0
	})
	return lines
}

// tagTime turns the parts of a time tag into a duration. The fraction is in
// tenths, hundredths or thousandths, depending on its digits.
func tagTime(min, sec, frac string) time.Duration {
	m, _ := strconv.Atoi(min)
	s, _ := strconv.Atoi(sec)
	d := time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	if frac != "" {
		f, _ := strconv.Atoi(frac)
		for range 3 - len(frac) {
			f *= 10
		}
		d += time.Duration(f) * time.Millisecond
	}
	return d
}

// CurrentLine returns the index of the line being sung at pos: the last one
// that started at or before it, or -1 before the first one.
func CurrentLine(lines []Line, pos time.Duration) int {
	// The first line that starts after pos, minus one.
	i, _ := slices.BinarySearchFunc(lines, pos, func(l Line, pos time.Duration) int {
		if l.Time <= pos {
			return -1
		}
		return 1
	})
	return i - 1
}

// PlainLines splits plain lyrics in lines, without the blank lines at the
// start and the end.
func PlainLines(s string) []string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(strings.Trim(s, "\n \t"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

// FromText makes lyrics from the synced and plain texts LRCLIB has. Either
// may be empty.
func FromText(synced, plain, source string) Lyrics {
	l := Lyrics{Synced: ParseLRC(synced), Plain: PlainLines(plain), Source: source}
	if len(l.Synced) == 0 {
		l.Synced = nil
	}
	if len(l.Plain) == 0 && len(l.Synced) > 0 {
		for _, line := range l.Synced {
			l.Plain = append(l.Plain, line.Text)
		}
	}
	return l
}
