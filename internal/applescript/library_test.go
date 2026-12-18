package applescript

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sebasreateguib/mixtui/internal/models"
)

func TestParseLibrary(t *testing.T) {
	songs, err := parseLibrary([]byte(`{"id":["A1","B2","C3"],"name":[" One ","Two","Gone"],"artist":["X","Y","Z"],"album":["L","M","N"],
		"seconds":[200.5,90,1],"genre":["Rock","",""],"year":[1999,0,0],"plays":[7,0,0],
		"played":["2025-10-16T12:00:00.000Z",null,null],"favorite":[true,false,false],"cloud":["subscription","unknown","no longer available"]}`))
	if err != nil || len(songs) != 2 {
		t.Fatalf("%d songs, %v", len(songs), err)
	}
	s := songs[0]
	if s.ID != "A1" || s.Name != "One" || s.Plays != 7 || s.Year != 1999 || !s.Favorite || s.Played.Year() != 2025 || s.Duration != 200.5 {
		t.Fatalf("song = %+v", s)
	}
	if !songs[1].Played.IsZero() {
		t.Fatal("a song never played has a date")
	}
	for _, bad := range []string{``, `{"id":["A"],"name":[]}`} {
		if _, err := parseLibrary([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// The scripts that change something in Music are only compiled here.
func TestScriptsCompile(t *testing.T) {
	if _, err := exec.LookPath("osacompile"); err != nil {
		t.Skip("no osacompile")
	}
	tracks := []models.Track{{ID: "ABC", Name: `Say "hi" \ bye`, Artist: "X"}, {ID: "DEF", Name: "Two"}, {Name: "no id"}}
	for name, script := range map[string]string{
		"play":     playLibraryTrackScript(tracks[0], true),
		"playlist": savePlaylistScript(`My "set"`, tracks),
		"empty":    savePlaylistScript("None", nil),
	} {
		if out, err := exec.Command("osacompile", "-o", filepath.Join(t.TempDir(), "s.scpt"), "-e", script).CombinedOutput(); err != nil {
			t.Errorf("%s: %s", name, out)
		}
	}
}
