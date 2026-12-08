package lyrics

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Query is the song to find the lyrics of. Album and Duration may be unknown:
// empty and 0.
type Query struct {
	Artist, Title, Album string
	Duration             float64 // seconds
}

// Key identifies the song, to keep its lyrics once they are found.
func (q Query) Key() string {
	return fmt.Sprintf("%s\x1f%s\x1f%s\x1f%d", strings.ToLower(q.Artist), strings.ToLower(q.Title),
		strings.ToLower(q.Album), int(math.Round(q.Duration)))
}

var (
	// bracketed is a part of a title between brackets.
	bracketed = regexp.MustCompile(`\s*(\([^()]*\)|\[[^\[\]]*\]|\{[^{}]*\}|【[^【】]*】)`)
	// noise is what makes a part between brackets not part of the song's name.
	noise = regexp.MustCompile(`(?i)\b(official|video|audio|lyrics?|letra|visuali[sz]er|m/?v|hd|hq|[48]k|\d{3,4}p|` +
		`remaster(ed)?|explicit|clean|colou?r coded|live|performance|version|edit|mono|stereo|` +
		`feat|ft|featuring|prod|with)\b`)
	// featuring is a guest artist, to the end of the title or of its part.
	featuring = regexp.MustCompile(`(?i)\s+(feat\.?|ft\.?|featuring)\s+[^()\[\]\-–—|]*`)
	// versionSuffix is the " - Remastered 2011" stores add to names.
	versionSuffix = regexp.MustCompile(`(?i)\s+[-–—]\s+[^-–—]*\b(remaster(ed)?|version|edit|mono|stereo|live)\b[^-–—]*$`)
	// dash separates the artist from the song in the titles of videos.
	dash = regexp.MustCompile(`\s+[-–—]\s+`)
)

// CleanTitle takes out of a song's title what is not its name: "(Official
// Video)", "[Lyrics]", "ft. Someone", " - Remastered 2011", and what follows
// a "|".
func CleanTitle(s string) string {
	return tidy(versionSuffix.ReplaceAllString(stripNoise(cutPipe(s)), ""))
}

// cutPipe leaves out what follows a "|", as in "Song | Official Video".
func cutPipe(s string) string {
	if i := strings.IndexAny(s, "|｜"); i > 0 {
		return s[:i]
	}
	return s
}

// stripNoise takes out the parts between brackets that are not part of the
// name, and the guest artists.
func stripNoise(s string) string {
	s = bracketed.ReplaceAllStringFunc(s, func(part string) string {
		if noise.MatchString(part) {
			return ""
		}
		return part
	})
	return featuring.ReplaceAllString(s, "")
}

// CleanArtist takes out of a channel's name what is not the artist's: the
// check mark of verified channels, " - Topic", "VEVO" and "Official".
func CleanArtist(s string) string {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "✓"))
	s = strings.TrimSuffix(s, " - Topic")
	s = strings.TrimSuffix(s, "VEVO")
	for _, suffix := range []string{" Official", " official", " Music"} {
		if t := strings.TrimSuffix(s, suffix); t != "" {
			s = t
		}
	}
	return tidy(s)
}

// PrimaryArtist is the first of the artists of a song: "A & B", "A, B",
// "A feat. B" and "A x B" are by A.
func PrimaryArtist(s string) string {
	s = featuring.ReplaceAllString(s, "")
	for _, sep := range []string{", ", " & ", " x ", " X ", " and ", " with "} {
		if i := strings.Index(s, sep); i > 0 {
			s = s[:i]
		}
	}
	return tidy(s)
}

// FromVideo guesses the song a video plays, from its title and channel.
// "Artist - Song (Official Video)" is by Artist; other titles are by the
// channel.
func FromVideo(title, channel string, duration float64) Query {
	q := Query{Artist: CleanArtist(channel), Title: CleanTitle(title), Duration: duration}
	if parts := dash.Split(cutPipe(title), 2); len(parts) == 2 {
		artist, song := tidy(stripNoise(parts[0])), CleanTitle(parts[1])
		if artist != "" && song != "" {
			q.Artist, q.Title = artist, song
		}
	}
	q.Title = strings.Trim(q.Title, `"“”'‘’`)
	return q
}

// tidy collapses spaces and trims the separators left at the ends.
func tidy(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.Trim(s, " -–—|:,")
}
