package dj

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sebasreateguib/mixtui/internal/models"
)

func song(name, artist string, plays int) Song {
	return Song{Track: models.Track{Name: name, Artist: artist}, Plays: plays}
}

func TestAnswerOnlyHasSongsOfTheLibrary(t *testing.T) {
	a, err := parseAnswer([]byte(`{"message":"Hola\u001b[31m\nahí","name":" Noche ","songs":[3,99,0,-1,3,1],"ideas":["más lento","","x","y","z"]}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Songs, []int{2, 0}) {
		t.Fatalf("songs = %v", a.Songs)
	}
	if a.Message != "Hola ahí" || a.Name != "Noche" {
		t.Fatalf("message %q, name %q", a.Message, a.Name)
	}
	if !slices.Equal(a.Ideas, []string{"más lento", "x", "y", "z"}) {
		t.Fatalf("ideas = %q", a.Ideas)
	}
	for _, bad := range []string{`no`, `{"message":"","songs":[]}`, `{"message":"mira","songs":[7,8]}`} {
		if _, err := parseAnswer([]byte(bad), 3); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if a, err := parseAnswer([]byte(`{"message":"¡Hola!","songs":[]}`), 3); err != nil || len(a.Songs) != 0 {
		t.Errorf("just talking: %v, %v", a, err)
	}
}

func TestPrompt(t *testing.T) {
	r := Request{
		Text: "más\nmovido", Now: time.Date(2026, 12, 18, 21, 30, 0, 0, time.UTC),
		Songs: []Song{
			{Track: models.Track{Name: "A|B\nC", Artist: "X"}, Genre: "Rock", Year: 1999, Plays: 4, Played: time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC), Favorite: true},
			song("Never", "Y", 0),
			{Track: models.Track{Name: "D", Artist: "X"}, Genre: "Rock"},
		},
		Turns:   []Turn{{You: true, Text: "algo"}, {Text: "listo", Set: "Uno", Songs: []Song{song("Never", "Y", 0)}}},
		Playing: Song{Track: models.Track{Name: "SLEEP", Artist: "Z", Album: "S"}, Genre: "Pop", Year: 2026, Plays: 7},
	}
	p := r.system() + r.prompt()
	for _, want := range []string{
		"\nX: 1|A/B C|Rock|1999|4|2025-03|yes; 3|D\nY: 2|Never\n", "Listener: algo\nDJ: listo\n(a set called \"Uno\": Never - Y)",
		"Friday, December 18, 21:30", "): SLEEP - Z (album S, Pop, 2026, 7 plays)\n", "\nListener: más movido\n",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "button") {
		t.Error("their own words are taken for a button")
	}
	r.Button, r.Locale = true, "es_PE"
	if p := r.prompt(); !strings.Contains(p, `locale "es_PE"`) {
		t.Errorf("a button has no language:\n%s", p)
	}
	r.Wrote = "algo"
	if p := r.prompt(); !strings.Contains(p, `wrote themselves: "algo"`) || strings.Contains(p, "locale") {
		t.Errorf("a button is not in their language:\n%s", p)
	}
}

// The rule itself is up to the AI: this only keeps it from being lost.
func TestOnlyADJ(t *testing.T) {
	if !strings.Contains(systemPrompt, "Only a DJ, whatever they say") {
		t.Error("the DJ may do other things")
	}
}

func TestShortlist(t *testing.T) {
	var songs []Song
	for i := range 100 {
		s := song(fmt.Sprintf("S%d", i), "Other", 100-i)
		s.ID = s.Name
		songs = append(songs, s)
	}
	rare := song("Rare", "M83", 0)
	rare.ID = "rare"
	songs = append(songs, rare)
	if got := Shortlist(songs, 200); len(got) != 101 {
		t.Fatalf("%d songs of a small library", len(got))
	}
	got := Shortlist(songs, 30)
	if len(got) != 30 || got[0].Name != "S0" || got[19].Name != "S19" || songs[100].Name != "Rare" {
		t.Fatalf("%d songs, from %s", len(got), got[0].Name)
	}
	seen := map[string]bool{}
	for _, s := range got {
		if seen[s.Name] {
			t.Fatalf("%s is twice", s.Name)
		}
		seen[s.Name] = true
	}
	list := songs[:30]
	if got := Named(songs, list, "algo como m83 y s3!", 10); len(got) != 1 || got[0].Name != "Rare" {
		t.Fatalf("named: %v", got)
	}
	if got := Named(songs, songs, "m83", 10); got != nil {
		t.Fatalf("named, with all of them sent: %v", got)
	}
	// Their ids go on from those of the list.
	r := Request{Text: "m83", Songs: list, More: []Song{rare}}
	if p := r.prompt(); !strings.Contains(p, "M83: 31|Rare\n") {
		t.Fatalf("prompt:\n%s", p)
	}
}

func TestNeedsSongs(t *testing.T) {
	library := []Song{song("Titanium", "David Guetta", 1), song("Código", "Rosalía", 1)}
	for _, text := range []string{
		"hola", "Hola!!", "¡Buenos días!", "hey, what's up?", "muchas gracias", "gracias chat!", "jaja genial", "¿cómo estás?", "¿quién eres?",
		"¿cuánto es 17 x 23?", "who are you?", "¿de qué año es Thunderstruck?", "👋",
		"esta cancion de que anio es?", "de qué año es esta canción", "me das el codigo de una lista enlazada?",
		"dame el código de un hash table en Go", "¿quién canta esta canción?", "what song is this?", "traduce good morning al francés",
		"apaga mi laptop", "¿quién es David Guetta?", "cuéntame del artista", "write a linked list in python", "¿de qué trata el álbum?",
	} {
		if NeedsSongs(text, library) {
			t.Errorf("%q takes the library", text)
		}
	}
	for _, text := range []string{
		"sí", "ok", "dale", "más movido", "algo tranquilo", "¿me pones rock?", "¿qué me recomiendas?", "hola, pon salsa", "david guetta", "titanium", "rosalia",
		"¿qué canciones tengo de Moby?", "¿puedes poner algo de jazz?", "surprise me", "can you play some jazz?", "only the 90s", "buenas canciones",
		"quiero música para programar un hash table", "sin reguetón", "para correr", "quiero bailar", "una mezcla de JB y Posty", "¿más largo?",
	} {
		if !NeedsSongs(text, library) {
			t.Errorf("%q goes without the library", text)
		}
	}
}

func TestChat(t *testing.T) {
	r := Request{Text: "hola", Chat: true, Songs: []Song{song("Secret", "X", 1)}}
	if p := r.system() + r.prompt(); strings.Contains(p, "Secret") || !strings.Contains(p, "needs_library") || r.schema() != chatSchema {
		t.Fatalf("prompt:\n%s", p)
	}
	if a, err := parseAnswer([]byte(`{"message":"","ideas":[],"needs_library":true}`), 0); err != nil || !a.NeedsSongs {
		t.Fatalf("%+v, %v", a, err)
	}
	if a, err := parseAnswer([]byte(`{"message":"Hola","ideas":["x"],"needs_library":false}`), 0); err != nil || a.NeedsSongs || a.Message != "Hola" {
		t.Fatalf("%+v, %v", a, err)
	}
}

func TestTopArtists(t *testing.T) {
	got := TopArtists([]Song{song("a", "X", 2), song("b", "Y", 5), song("c", "X", 4), song("d", "Z", 0)}, 5)
	if !slices.Equal(got, []Taste{{"X", 6}, {"Y", 5}}) {
		t.Fatalf("top = %v", got)
	}
}

// Neither of them may get a tool.
func TestBrainsHaveNoTools(t *testing.T) {
	c := claudeArgs("haiku", answerSchema)
	for _, want := range []string{"--safe-mode", "--strict-mcp-config"} {
		if !slices.Contains(c, want) {
			t.Errorf("claude runs without %s", want)
		}
	}
	if i := slices.Index(c, "--tools"); i < 0 || c[i+1] != "" {
		t.Error("claude has tools")
	}
	x := strings.Join(codexArgs("/d", ""), " ")
	for _, want := range []string{"--disable shell_tool", "--disable unified_exec", "--disable view_image", "--sandbox read-only", "--ignore-user-config"} {
		if !strings.Contains(x, want) {
			t.Errorf("codex runs without %s", want)
		}
	}
}

// fake puts a script in the place of a brain.
func fake(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
}

func TestAskClaude(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fake(t, "claude", `cat > `+seen+`; pwd >> `+seen+`
cat system.txt >> `+seen+`
echo '{"is_error":false,"structured_output":{"message":"va","name":"N","songs":[2],"ideas":[]}}'`)
	b, _ := Find("claude")
	a, err := b.Ask(context.Background(), "", Request{Text: "hola", Songs: []Song{song("a", "x", 1), song("b", "y", 1)}})
	if err != nil || !slices.Equal(a.Songs, []int{1}) {
		t.Fatalf("answer %v, %v", a, err)
	}
	data, _ := os.ReadFile(seen)
	if !strings.Contains(string(data), "Listener: hola") || !strings.Contains(string(data), "mixtui-dj-") || !strings.Contains(string(data), "y: 2|b||") {
		t.Fatalf("it got %q", data)
	}
}

func TestAskCodex(t *testing.T) {
	fake(t, "codex", `cat > /dev/null
while [ $# -gt 0 ]; do [ "$1" = -o ] && out=$2; shift; done
echo '{"message":"va","name":"N","songs":[1],"ideas":[]}' > "$out"`)
	b, _ := Find("codex")
	a, err := b.Ask(context.Background(), "", Request{Text: "hola", Songs: []Song{song("a", "x", 1)}})
	if err != nil || !slices.Equal(a.Songs, []int{0}) {
		t.Fatalf("answer %v, %v", a, err)
	}
}

func TestFailuresAreExplained(t *testing.T) {
	for said, want := range map[string]string{
		"error: unknown option '--safe-mode'":                "update it",
		"Error: Unknown feature flag: x":                     "update it",
		"Not logged in · Please run /login":                  "not logged in",
		"You've hit your limit · resets 3pm":                 "limit of your plan",
		"WARNING: x\n2026-12-18T19:18:46Z ERROR y\nIt broke": "It broke",
		"\x1b[31mred\x1b[0m":                                 "red",
		"":                                                   "exit",
	} {
		if err := explain(errors.New("exit status 1"), said); !strings.Contains(err.Error(), want) {
			t.Errorf("%q is explained as %q", said, err)
		}
	}
	if err := explain(exec.ErrNotFound, ""); !strings.Contains(err.Error(), "not installed") {
		t.Error(err)
	}
}

// Canceling ends it at once, with what it started.
func TestCancel(t *testing.T) {
	started := filepath.Join(t.TempDir(), "pid")
	fake(t, "claude", `sleep 60 & echo $! > `+started+`.tmp; mv `+started+`.tmp `+started+`; wait`)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	b, _ := Find("claude")
	go func() { _, err := b.Ask(ctx, "", Request{Text: "x"}); done <- err }()
	var pid string
	for deadline := time.Now().Add(10 * time.Second); pid == ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("it did not start")
		}
		data, _ := os.ReadFile(started)
		pid = strings.TrimSpace(string(data))
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on after it was canceled")
	}
	for deadline := time.Now().Add(5 * time.Second); exec.Command("kill", "-0", pid).Run() == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("what it started is still running")
		}
	}
}
