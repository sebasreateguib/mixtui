package applescript

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sebasreateguib/mixtui/internal/dj"
	"github.com/sebasreateguib/mixtui/internal/models"
)

// libraryScript reads the library by whole columns, like GetTracks. It is
// JavaScript because AppleScript writes dates in the language of the system.
const libraryScript = `
function run() {
	const t = Application("Music").libraryPlaylists[0].tracks
	return JSON.stringify({
		id: t.persistentID(), name: t.name(), artist: t.artist(), album: t.album(), seconds: t.duration(),
		genre: t.genre(), year: t.year(), plays: t.playedCount(), played: t.playedDate(), favorite: t.favorited(),
		cloud: t.cloudStatus(),
	})
}`

// GetLibrary returns the songs of the library, with how much they are played.
func GetLibrary() ([]dj.Song, error) {
	out, err := exec.Command("osascript", "-l", "JavaScript", "-e", libraryScript).Output()
	if err != nil {
		return nil, errors.New("Music did not answer")
	}
	return parseLibrary(out)
}

func parseLibrary(out []byte) ([]dj.Song, error) {
	var c struct {
		ID, Name, Artist, Album, Genre, Cloud []string
		Seconds                               []float64
		Year, Plays                           []int
		Played                                []*time.Time
		Favorite                              []bool
	}
	if err := json.Unmarshal(out, &c); err != nil {
		return nil, fmt.Errorf("unexpected reply from Music: %w", err)
	}
	n := len(c.ID)
	for _, l := range []int{
		len(c.Name), len(c.Artist), len(c.Album), len(c.Genre), len(c.Cloud), len(c.Seconds),
		len(c.Year), len(c.Plays), len(c.Played), len(c.Favorite),
	} {
		if l != n {
			return nil, errors.New("unexpected reply from Music: uneven columns")
		}
	}
	songs := make([]dj.Song, 0, n)
	for i := range n {
		// Songs that left the catalog stay in the library, but do not play.
		if c.Cloud[i] == "no longer available" || c.Cloud[i] == "removed" || strings.TrimSpace(c.Name[i]) == "" {
			continue
		}
		s := dj.Song{
			Track: models.Track{
				ID: c.ID[i], Name: strings.TrimSpace(c.Name[i]), Artist: strings.TrimSpace(c.Artist[i]),
				Album: strings.TrimSpace(c.Album[i]), Duration: c.Seconds[i],
			},
			Genre: c.Genre[i], Year: c.Year[i], Plays: c.Plays[i], Favorite: c.Favorite[i],
		}
		if c.Played[i] != nil {
			s.Played = *c.Played[i]
		}
		songs = append(songs, s)
	}
	return songs, nil
}

// PlayLibraryTrack plays a track by its ID, which tells apart two with the same
// tags, or by its tags when the library does not have that ID anymore.
func PlayLibraryTrack(track models.Track, shuffleAfter bool) error {
	return runSilent(playLibraryTrackScript(track, shuffleAfter))
}

func playLibraryTrackScript(track models.Track, shuffleAfter bool) string {
	return fmt.Sprintf(`
tell application "Music"
	set found to (tracks of library playlist 1 whose persistent ID is "%s")
	if (count of found) is 0 then set found to (tracks of library playlist 1 whose name is "%s" and artist is "%s" and album is "%s")
	if (count of found) is 0 then error "TRACK_NOT_FOUND"
	set shuffle enabled to false
	play item 1 of found
	set player position to 0
	set shuffle enabled to %t
end tell`, escapeAppleScriptString(track.ID), escapeAppleScriptString(track.Name),
		escapeAppleScriptString(track.Artist), escapeAppleScriptString(track.Album), shuffleAfter)
}

// SavePlaylist makes a playlist with the tracks, found by their ID. Music allows
// several playlists with one name, and the app finds them by it: a number is
// added to a name that is taken. It returns the name and how many it has.
func SavePlaylist(name string, tracks []models.Track) (string, int, error) {
	out, err := run(savePlaylistScript(name, tracks))
	if err != nil {
		return "", 0, errors.New("Music could not save the playlist")
	}
	count, saved, _ := strings.Cut(out, "\x1f")
	n, _ := strconv.Atoi(count)
	if n == 0 {
		return "", 0, errors.New("none of the songs is in the library anymore")
	}
	return saved, n, nil
}

func savePlaylistScript(name string, tracks []models.Track) string {
	ids := make([]string, 0, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			ids = append(ids, `"`+escapeAppleScriptString(t.ID)+`"`)
		}
	}
	return fmt.Sprintf(`
tell application "Music"
	set wanted to "%s"
	set theName to wanted
	set n to 2
	repeat while exists (user playlist theName)
		set theName to wanted & " " & n
		set n to n + 1
	end repeat
	set found to {}
	repeat with i in {%s}
		set t to (tracks of library playlist 1 whose persistent ID is (contents of i))
		if (count of t) > 0 then set end of found to item 1 of t
	end repeat
	if (count of found) is 0 then return "0" & (character id 31)
	set p to make new user playlist with properties {name:theName}
	set added to 0
	repeat with t in found
		try
			duplicate (contents of t) to p
			set added to added + 1
		end try
	end repeat
	return (added as text) & (character id 31) & theName
end tell`, escapeAppleScriptString(name), strings.Join(ids, ", "))
}
