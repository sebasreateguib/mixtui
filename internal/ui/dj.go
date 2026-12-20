package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/applescript"
	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/dj"
	"github.com/sebasreateguib/mixtui/internal/models"
	"github.com/sebasreateguib/mixtui/internal/ui/panels"
	"github.com/sebasreateguib/mixtui/internal/ui/theme"
)

// While the Super DJ is shown, the lists on the left are its own.
const (
	djVibes = panelPlaylists
	djSets  = panelArtists
	djTaste = panelAlbums

	maxDJSets  = 50
	maxDJTaste = 30
	// maxDJTurns is how many messages of the conversation go with a request.
	maxDJTurns = 10
	// maxDJNamed is how many songs are added for being named in a request.
	maxDJNamed = 200

	djTimeout = 3 * time.Minute
)

// kindSet is the context of a set of the DJ, with its ID, and kindMix that of a
// set added to what was playing.
const (
	kindSet = "set"
	kindMix = "mix"
)

// vibes are requests of one key: what the list shows, and what they ask for.
var vibes = [][2]string{
	{"Focus", "Music to focus on work or study: calm, steady, with few words, nothing that asks for attention."},
	{"Late night", "Music for late at night: slow, intimate, dark or dreamy."},
	{"Party", "Music for a party: songs to dance and sing, high energy from the start."},
	{"Road trip", "Music for a long drive: songs to sing along and keep going."},
	{"Rainy day", "Music for a rainy day at home: warm, mellow, a bit melancholic."},
	{"Forgotten favorites", "Songs I used to play a lot and have not heard for a long time."},
	{"Surprise me", "Surprise me: a set I would not make myself, with songs I rarely play and that go well together."},
}

// firstIdeas are offered until the DJ gives its own.
var firstIdeas = []string{"something to study", "surprise me", "only the 90s", "songs I forgot"}

// djState is everything about the Super DJ. With it on, the main column is a
// conversation with an AI, which chooses songs of the library of Apple Music.
// The sets it makes are played like any other list (see playSet).
type djState struct {
	on      bool
	sides   [sideLists]panels.SideList
	input   textinput.Model
	writing bool // while the chat is focused, the keys go to the box

	messages []djMessage
	ideas    []string
	idea     int // in the box, -1 if none
	scroll   int // lines up from the end
	revision int // grows with every change to the conversation

	songs int             // in the library, 0 until it is known
	known []dj.Song       // the library, as it was read last
	list  djList          // the songs that were sent last
	sets  []*config.DJSet // newest first, kept between runs

	asking  *djAsking // the request that is being answered
	seq     int
	pending *djRequest // waits for an AI to be chosen
	moves   bool       // its frames are coming

	picker   panels.DJPicker
	deleting *config.DJSet       // the one the popup asks about
	mixes    map[string][]origin // what the tracks of each mix are from
}

type djMessage struct {
	you    bool
	text   string
	asked  string // what it stands for, when it is not the text
	button bool   // it was not written by the user
	failed bool
	set    *config.DJSet
}

// djRequest is what is asked for: text is shown, and asked goes to the AI.
type djRequest struct {
	text, asked string
	button      bool
}

// djList are the songs that go with the requests. They stay the same for a
// while, even if their plays change, because an AI that has just read them does
// not have to read them again.
type djList struct {
	songs []dj.Song
	ids   string // of the whole library, to tell if it changed
	at    time.Time
}

// djListLife is about how long Claude remembers what it read.
const djListLife = 55 * time.Minute

type djAsking struct {
	seq      int
	ctx      context.Context
	chat     bool // asked without the songs
	request  djRequest
	brain    dj.Brain
	model    string
	cancel   context.CancelFunc
	since    time.Time
	choosing time.Time // when the library was read, zero before
	plays    int
}

// origin is where a track of a mix comes from: its list and its place in it.
// Without a list, it is a track that Music was playing.
type origin struct {
	ctx   trackContext
	index int
}

// djLibraryMsg is the library, for the request seq, or to show what it has.
type djLibraryMsg struct {
	seq   int
	songs []dj.Song
	err   error
}

type djAnswerMsg struct {
	seq    int
	songs  []dj.Song // those it chose from
	answer dj.Answer
	took   time.Duration
	err    error
}

type djSavedMsg struct {
	set   *config.DJSet
	name  string
	count int
	err   error
}

type djAnimMsg struct{}

func djAnimCmd() tea.Cmd {
	return tea.Tick(time.Second/30, func(time.Time) tea.Msg { return djAnimMsg{} })
}

func newDJState(sets []config.DJSet) djState {
	input := textinput.New()
	input.Prompt = ""
	input.CharLimit = 400
	d := djState{
		sides: [sideLists]panels.SideList{
			panels.NewSideList("1", "Vibes"),
			panels.NewSideList("2", "Past sets"),
			panels.NewSideList("3", "Your taste"),
		},
		input: input,
		ideas: firstIdeas,
		idea:  -1,
		mixes: map[string][]origin{},
	}
	for i := range sets {
		d.sets = append(d.sets, &sets[i])
	}
	items := make([]panels.SideItem, len(vibes))
	for i, v := range vibes {
		items[i] = panels.SideItem{Label: v[0], Value: v[1]}
	}
	d.sides[djVibes].SetItems(items)
	d.sides[djSets].SetEmpty("No sets yet")
	d.sides[djSets].SetItems(setItems(d.sets))
	d.sides[djTaste].SetEmpty("Play some music first")
	return d
}

func setItems(sets []*config.DJSet) []panels.SideItem {
	items := make([]panels.SideItem, len(sets))
	for i, s := range sets {
		items[i] = panels.SideItem{Label: s.Name, Value: s.ID, Count: len(s.Songs)}
	}
	return items
}

func setTracks(s *config.DJSet) []models.Track {
	tracks := make([]models.Track, len(s.Songs))
	for i, x := range s.Songs {
		tracks[i] = models.Track{ID: x.ID, Name: x.Name, Artist: x.Artist, Album: x.Album, Duration: x.Duration}
	}
	return tracks
}

// djSet returns the set with that ID, nil if it is not kept anymore.
func (a App) djSet(id string) *config.DJSet {
	for _, s := range a.dj.sets {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// djWriting reports whether the keys go to the box of the chat.
func (a App) djWriting() bool {
	return a.dj.on && a.dj.writing && a.focus == panelTracks && !a.visFull
}

// toggleDJ shows or hides the Super DJ. Hiding it does not stop its set, nor
// the answer that is on its way.
func (a *App) toggleDJ() tea.Cmd {
	a.yt.on, a.yt.full, a.radio.on = false, false, false
	a.yt.anim = videoTransition{}
	a.dj.on = !a.dj.on
	music := a.openMusic() // also to go back to it
	if !a.dj.on {
		a.relayout()
		return music
	}
	cmds := []tea.Cmd{music, a.focusPanel(panelTracks)}
	if a.dj.songs == 0 {
		cmds = append(cmds, fetchDJLibrary(0))
	}
	if _, ok := dj.Find(a.config.DJ.Brain); !ok {
		a.openDJPicker()
	}
	return tea.Batch(cmds...)
}

// writeToDJ gives the keys to the box.
func (a *App) writeToDJ() tea.Cmd {
	a.dj.writing = true
	return a.dj.input.Focus()
}

func fetchDJLibrary(seq int) tea.Cmd {
	return func() tea.Msg {
		if err := applescript.Open(context.Background()); err != nil {
			return djLibraryMsg{seq, nil, err}
		}
		songs, err := applescript.GetLibrary()
		return djLibraryMsg{seq, songs, err}
	}
}

// receiveDJLibrary shows what the library has and, if a request waits for it,
// passes both to the AI.
func (a *App) receiveDJLibrary(msg djLibraryMsg) tea.Cmd {
	if msg.err == nil {
		a.dj.songs, a.dj.known = len(msg.songs), msg.songs
		top := dj.TopArtists(msg.songs, maxDJTaste)
		items := make([]panels.SideItem, len(top))
		for i, t := range top {
			items[i] = panels.SideItem{Label: t.Artist, Value: t.Artist, Count: t.Plays}
		}
		a.dj.sides[djTaste].SetItems(items)
		a.dj.revision++
	} else if msg.seq == 0 {
		a.dj.sides[djTaste].SetEmpty("Press R to retry")
		a.dj.sides[djTaste].SetItems(nil)
	}
	asking := a.dj.asking
	if asking == nil || msg.seq != asking.seq {
		return nil
	}
	switch {
	case msg.err != nil:
		a.djFailed(msg.err)
		return nil
	case len(msg.songs) == 0:
		a.djFailed(errors.New("your library is empty: add some music to it first"))
		return nil
	}
	asking.choosing, asking.chat = time.Now(), false
	for _, s := range msg.songs {
		asking.plays += s.Plays
	}
	r := a.djPrompt(asking.request)
	r.Songs = a.djSongsFrom(msg.songs)
	r.More = dj.Named(msg.songs, r.Songs, asking.request.text+" "+asking.request.asked, maxDJNamed)
	return asking.ask(r)
}

// ask passes r to the AI.
func (q djAsking) ask(r dj.Request) tea.Cmd {
	return func() tea.Msg {
		start := time.Now()
		answer, err := q.brain.Ask(q.ctx, q.model, r)
		return djAnswerMsg{q.seq, slices.Concat(r.Songs, r.More), answer, time.Since(start), err}
	}
}

// djSongsFrom returns the songs of the library to send: those of the last time,
// unless the library changed or it was long ago.
func (a *App) djSongsFrom(library []dj.Song) []dj.Song {
	var ids strings.Builder
	for _, s := range library {
		ids.WriteString(s.ID + " ")
	}
	if l := a.dj.list; l.ids != ids.String() || time.Since(l.at) > djListLife {
		a.dj.list = djList{dj.Shortlist(library, dj.MaxSongs), ids.String(), time.Now()}
	}
	return a.dj.list.songs
}

// djPrompt is the request without the songs: the words and what was said before.
func (a *App) djPrompt(req djRequest) dj.Request {
	r := dj.Request{Text: req.asked, Button: req.button, Locale: os.Getenv("LANG"), Now: time.Now()}
	if a.isPlaying() {
		r.Playing = a.librarySong(a.nowPlaying.Track)
	}
	last := a.lastSet()
	// The last message is the request itself.
	for _, m := range a.dj.messages[:max(0, len(a.dj.messages)-1)] {
		if m.failed {
			continue
		}
		t := dj.Turn{You: m.you, Text: m.text}
		if m.asked != "" {
			t.Text = m.asked
		}
		if m.set != nil {
			t.Set = m.set.Name
			if m.set == last {
				for _, track := range setTracks(m.set) {
					t.Songs = append(t.Songs, a.librarySong(track))
				}
			}
		}
		if m.you && !m.button {
			r.Wrote = m.text
		}
		r.Turns = append(r.Turns, t)
	}
	r.Turns = r.Turns[max(0, len(r.Turns)-maxDJTurns):]
	if i := slices.IndexFunc(a.dj.sets, func(s *config.DJSet) bool { return s.Request != "" }); r.Wrote == "" && i >= 0 {
		r.Wrote = a.dj.sets[i].Request // in an earlier run
	}
	return r
}

// librarySong adds to a track what the library knows about it.
func (a App) librarySong(t models.Track) dj.Song {
	i := slices.IndexFunc(a.dj.known, func(s dj.Song) bool { return t.ID != "" && s.ID == t.ID })
	if i < 0 {
		i = slices.IndexFunc(a.dj.known, func(s dj.Song) bool { return s.Same(t) })
	}
	if i < 0 {
		return dj.Song{Track: t}
	}
	return a.dj.known[i]
}

// djNeedsSongs reports whether the library goes with a request. The buttons and
// the ideas of the DJ always ask for a set.
func (a App) djNeedsSongs(req djRequest) bool {
	return req.button || slices.Contains(a.dj.ideas, req.text) || dj.NeedsSongs(req.asked, a.dj.known)
}

// askDJ sends a request, or asks first which AI has to answer it.
func (a *App) askDJ(req djRequest) tea.Cmd {
	if req.asked == "" {
		req.asked = req.text
	}
	if a.dj.asking != nil {
		a.setNotice("The DJ is still choosing: esc cancels")
		return nil
	}
	brain, ok := dj.Find(a.config.DJ.Brain)
	if !ok {
		a.dj.pending = &req
		a.openDJPicker()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), djTimeout)
	a.dj.seq++
	a.dj.asking = &djAsking{
		seq: a.dj.seq, ctx: ctx, request: req, chat: !a.djNeedsSongs(req),
		brain: brain, model: a.config.DJ.Model, cancel: cancel, since: time.Now(),
	}
	a.djSay(djMessage{you: true, text: req.text, asked: req.asked, button: req.button})
	a.dj.input.SetValue("")
	a.dj.idea = -1
	cmds := []tea.Cmd{a.focusPanel(panelTracks)}
	if a.dj.asking.chat {
		r := a.djPrompt(req)
		r.Chat = true
		cmds = append(cmds, a.dj.asking.ask(r))
	} else {
		cmds = append(cmds, fetchDJLibrary(a.dj.seq))
	}
	if !a.dj.moves {
		a.dj.moves = true
		cmds = append(cmds, djAnimCmd())
	}
	return tea.Batch(cmds...)
}

func (a *App) stepDJ() tea.Cmd {
	if a.dj.asking == nil {
		a.dj.moves = false
		return nil
	}
	return djAnimCmd()
}

// djSay adds a message, and shows it.
func (a *App) djSay(m djMessage) {
	a.dj.messages = append(a.dj.messages, m)
	a.dj.scroll = 0
	a.dj.revision++
}

func (a *App) djFailed(err error) {
	a.stopAsking()
	text := strings.TrimSuffix(err.Error(), ".") + "."
	if errors.Is(err, context.DeadlineExceeded) {
		text = "It took too long to answer. Try again."
	}
	a.djSay(djMessage{text: "I could not make the set. " + text, failed: true})
}

func (a *App) stopAsking() {
	if a.dj.asking != nil {
		a.dj.asking.cancel()
		a.dj.asking = nil
		a.dj.revision++
	}
}

func (a *App) cancelDJ() {
	a.stopAsking()
	a.djSay(djMessage{text: "Canceled. What plays did not change.", failed: true})
}

func (a *App) receiveDJAnswer(msg djAnswerMsg) tea.Cmd {
	asking := a.dj.asking
	if asking == nil || msg.seq != asking.seq {
		return nil // canceled
	}
	if msg.err != nil {
		a.djFailed(msg.err)
		a.noticeDJ("The Super DJ could not make your set")
		return nil
	}
	if msg.answer.NeedsSongs {
		if !asking.chat {
			a.djFailed(errors.New("the answer could not be understood, try again"))
			return nil
		}
		asking.chat = false
		a.dj.revision++
		return fetchDJLibrary(asking.seq)
	}
	a.stopAsking()
	a.dj.ideas, a.dj.idea = msg.answer.Ideas, -1
	if len(a.dj.ideas) == 0 {
		a.dj.ideas = firstIdeas
	}
	var save tea.Cmd
	if !asking.chat { // without the songs it takes less
		a.learnDJTime(asking.brain.Label(asking.model), msg.took)
		save = a.saveConfig()
	}

	m := djMessage{text: msg.answer.Message}
	if len(msg.answer.Songs) == 0 {
		a.djSay(m)
		a.noticeDJ("The Super DJ answered")
		return save
	}
	set := &config.DJSet{
		ID: strconv.FormatInt(time.Now().UnixNano(), 36), Name: msg.answer.Name, Message: msg.answer.Message, Made: time.Now(),
	}
	if !asking.request.button {
		set.Request = asking.request.text
	}
	for _, i := range msg.answer.Songs {
		s := msg.songs[i]
		set.Songs = append(set.Songs, config.DJSong{ID: s.ID, Name: s.Name, Artist: s.Artist, Album: s.Album, Duration: s.Duration})
	}
	m.set = set
	a.djSay(m)
	a.dj.sets = append([]*config.DJSet{set}, a.dj.sets...)
	a.dj.sets = a.dj.sets[:min(len(a.dj.sets), maxDJSets)]
	a.dj.sides[djSets].SetItems(setItems(a.dj.sets))
	a.dj.sides[djSets].Select(set.ID)
	a.noticeDJ("Your set is ready: " + set.Name)
	return tea.Batch(save, a.saveDJSets())
}

// noticeDJ tells something of the DJ while it is not on the screen.
func (a *App) noticeDJ(text string) {
	if !a.dj.on {
		a.setNotice(text + " - press d")
	}
}

func (a *App) saveDJSets() tea.Cmd {
	sets := make([]config.DJSet, len(a.dj.sets))
	for i, s := range a.dj.sets {
		sets[i] = *s
	}
	save := config.SaveDJSetsLater(sets)
	return func() tea.Msg { return configSavedMsg{save()} }
}

// learnDJTime moves the estimate for an AI towards what it took this time.
func (a *App) learnDJTime(label string, took time.Duration) {
	seconds := map[string]float64{label: took.Seconds()}
	for k, v := range a.config.DJ.Seconds { // a new one: saves read the old one
		if k == label {
			v = v*0.6 + took.Seconds()*0.4
		}
		seconds[k] = v
	}
	a.config.DJ.Seconds = seconds
}

// lastSet is the set that the keys act on: the latest one of the conversation.
func (a App) lastSet() *config.DJSet {
	for _, m := range slices.Backward(a.dj.messages) {
		if m.set != nil {
			return m.set
		}
	}
	return nil
}

// setPlaying returns the place in the set of the song that plays, from 1, or 0
// if what plays is something else.
func (a App) setPlaying(s *config.DJSet) int {
	if !a.hasContextualPlayback() || a.radioActive() || a.ytActive() || a.nowPlaying.State == models.StateStopped {
		return 0
	}
	if o := a.playingOrigin(); o.ctx == (trackContext{kindSet, s.ID}) {
		return o.index
	}
	return 0
}

// playingOrigin is the list that the current track is from, which for a mix is
// the one it was made with.
func (a App) playingOrigin() origin { return a.originOf(a.playbackTrackIndex) }

func (a App) originOf(index int) origin {
	if a.playback.kind != kindMix {
		return origin{a.playback, index}
	}
	if from := a.dj.mixes[a.playback.value]; index >= 1 && index <= len(from) {
		return from[index-1]
	}
	return origin{}
}

// playSet plays a set from its start, in its order.
func (a *App) playSet(s *config.DJSet) tea.Cmd {
	if s == nil || len(s.Songs) == 0 {
		return nil
	}
	if a.setPlaying(s) > 0 {
		a.setNotice("This set is already on")
		return nil
	}
	ctx := trackContext{kindSet, s.ID}
	a.trackCache[ctx] = setTracks(s)
	cmd := a.stopOthers()
	a.setPlaybackContext(ctx, 0)
	a.inOrder()
	return tea.Batch(cmd, a.playIndex(1))
}

// inOrder turns shuffle off: the order of a set is the work of the DJ.
func (a *App) inOrder() {
	a.playbackShuffleOn, a.playbackOrder = false, nil
	a.nowPlaying.ShuffleEnabled = false
	a.syncNowPlayingPanel()
}

// addSet puts a set after the current track. What followed it goes after.
func (a *App) addSet(s *config.DJSet) tea.Cmd {
	if s == nil {
		a.setNotice("Ask for a set first")
		return nil
	}
	current := a.nowPlaying.Track
	if current.Name == "" || a.nowPlaying.State == models.StateStopped || a.radioActive() || a.ytActive() {
		a.setNotice("Nothing of Apple Music is playing: enter plays the set")
		return nil
	}

	var tracks []models.Track
	var from []origin
	add := func(t models.Track, o origin) { tracks, from = append(tracks, t), append(from, o) }
	list := a.playbackTracks()
	known := a.hasContextualPlayback() && a.playbackTrackIndex <= len(list) && list[a.playbackTrackIndex-1].Same(current)
	if known {
		first := 0
		for a.step(first-1) > 0 {
			first--
		}
		for d := first; d < 0; d++ {
			add(list[a.step(d)-1], a.originOf(a.step(d)))
		}
		add(list[a.playbackTrackIndex-1], a.playingOrigin())
	} else {
		add(current, origin{})
	}
	place := len(tracks)
	for i, t := range setTracks(s) {
		add(t, origin{trackContext{kindSet, s.ID}, i + 1})
	}
	for d := 1; known && a.step(d) > 0; d++ {
		add(list[a.step(d)-1], a.originOf(a.step(d)))
	}

	before := a.playback
	ctx := trackContext{kindMix, strconv.FormatInt(time.Now().UnixNano(), 36)}
	a.trackCache[ctx], a.dj.mixes[ctx.value] = tracks, from
	a.setPlaybackContext(ctx, place)
	if before.kind == kindMix {
		delete(a.trackCache, before)
		delete(a.dj.mixes, before.value)
	}
	a.inOrder()
	a.expected = current
	a.ownAt = time.Now()
	a.setNotice(fmt.Sprintf("%d songs after this one", len(s.Songs)))
	return a.refreshQueue()
}

// playAt plays a track of the context in Music.
func (a *App) playAt(index int) tea.Cmd {
	o := a.originOf(index)
	tracks := a.playbackTracks()
	switch {
	case o.ctx.kind == kindSet && index <= len(tracks):
		return doPlaySetTrack(tracks[index-1], a.playbackShuffleOn)
	case o.ctx.kind == "" && index <= len(tracks):
		return doPlayLibraryTrack(tracks[index-1])
	}
	return doPlayTrackInContext(o.ctx.kind, o.ctx.value, o.index, a.playbackShuffleOn)
}

func doPlaySetTrack(track models.Track, shuffleAfter bool) tea.Cmd {
	return func() tea.Msg {
		_ = applescript.PlayLibraryTrack(track, shuffleAfter)
		time.Sleep(trackDelay)
		np, _ := applescript.GetNowPlaying()
		return nowPlayingMsg(np)
	}
}

func (a *App) savePlaylist(s *config.DJSet) tea.Cmd {
	switch {
	case s == nil:
		a.setNotice("Ask for a set first")
		return nil
	case s.Saved != "":
		a.setNotice("Already saved as " + s.Saved)
		return nil
	}
	a.setNotice("Saving the playlist…")
	name, tracks := s.Name, setTracks(s)
	s.Saved = name // a second press does not make another one
	a.dj.revision++
	return func() tea.Msg {
		saved, count, err := applescript.SavePlaylist(name, tracks)
		return djSavedMsg{s, saved, count, err}
	}
}

func (a *App) receiveDJSaved(msg djSavedMsg) tea.Cmd {
	a.dj.revision++
	if msg.err != nil {
		msg.set.Saved = ""
		a.setNotice(msg.err.Error())
		return nil
	}
	msg.set.Saved = msg.name
	a.setNotice(fmt.Sprintf("Playlist %s: %d songs", msg.name, msg.count))
	return tea.Batch(a.saveDJSets(), fetchPlaylists())
}

// djBrains are the ones of the popup, with the model in use.
func (a *App) djBrains() []panels.DJBrain {
	var brains []panels.DJBrain
	for _, b := range dj.Brains {
		model := 0
		if b.Name == a.config.DJ.Brain {
			model = max(0, slices.Index(b.Models, a.config.DJ.Model))
		}
		brains = append(brains, panels.DJBrain{
			Name: b.Name, Title: b.Title, Models: b.Models, Model: model, Installed: b.Installed(), Install: b.Install,
		})
	}
	return brains
}

func (a *App) openDJPicker() {
	a.dj.picker.Open(a.djBrains(), a.config.DJ.Brain)
	a.popup = popupDJ
}

func (a *App) handleDJPickerKey(key string) tea.Cmd {
	switch key {
	case "esc", "q", "ctrl+g":
		a.popup, a.dj.pending = popupNone, nil
	case "enter":
		b := a.dj.picker.Selected()
		if !b.Installed {
			a.setNotice(b.Title + " is not installed: see " + b.Install)
			return nil
		}
		a.popup = popupNone
		a.config.DJ.Brain, a.config.DJ.Model = b.Name, a.dj.picker.SelectedModel()
		a.dj.revision++
		cmd := a.saveConfig()
		if req := a.dj.pending; req != nil {
			a.dj.pending = nil
			return tea.Batch(cmd, a.askDJ(*req))
		}
		return cmd
	default:
		a.dj.picker.HandleKey(key)
	}
	return nil
}

// handleDJWriting handles the keys while they go to the box.
func (a *App) handleDJWriting(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case "esc":
		switch {
		case a.dj.asking != nil:
			a.cancelDJ()
		case a.dj.input.Value() != "":
			a.setDJInput("", -1)
		default:
			a.dj.writing = false
			a.dj.input.Blur()
		}
		return nil
	case "enter":
		text := strings.TrimSpace(a.dj.input.Value())
		if text == "" {
			return a.playDJ()
		}
		return a.askDJ(djRequest{text: text, button: slices.Contains(firstIdeas, text)})
	case "tab", "shift+tab":
		if n := len(a.dj.ideas); n > 0 && a.dj.asking == nil {
			i := (a.dj.idea + 1) % n
			if key == "shift+tab" {
				i = (max(a.dj.idea, 0) + n - 1) % n
			}
			a.setDJInput(a.dj.ideas[i], i)
		}
		return nil
	case "up", "down", "pgup", "pgdown":
		a.scrollDJ(key)
		return nil
	}
	if cmd, ok := a.handleDJAction(key); ok {
		return cmd
	}
	before := a.dj.input.Value()
	var cmd tea.Cmd
	a.dj.input, cmd = a.dj.input.Update(msg)
	if a.dj.input.Value() != before {
		a.dj.idea = -1
	}
	return cmd
}

func (a *App) setDJInput(text string, idea int) {
	a.dj.input.SetValue(text)
	a.dj.input.CursorEnd()
	a.dj.idea = idea
}

// handleDJAction handles the keys that act on the set, in the box or out of it.
func (a *App) handleDJAction(key string) (cmd tea.Cmd, ok bool) {
	switch key {
	case "ctrl+a":
		return a.addSet(a.lastSet()), true
	case "ctrl+s":
		return a.savePlaylist(a.lastSet()), true
	case "ctrl+g":
		a.openDJPicker()
		return nil, true
	}
	return nil, false
}

// playDJ plays the latest set.
func (a *App) playDJ() tea.Cmd {
	if a.dj.asking != nil {
		a.setNotice("The DJ is still choosing: esc cancels")
		return nil
	}
	return a.playSet(a.lastSet())
}

// handleDJKey handles the keys that mean something else with the DJ than in the
// library. The others are for all the modes.
func (a *App) handleDJKey(key string) (cmd tea.Cmd, ok bool) {
	switch key {
	case "/":
		return a.focusPanel(panelTracks), true
	case "enter":
		switch {
		case a.focus < sideLists:
			return a.openDJSide(), true
		case a.focus == panelTracks && a.lastSet() != nil:
			return a.playDJ(), true
		case a.focus == panelTracks:
			return a.writeToDJ(), true
		}
		return nil, false // Up Next
	case "esc":
		switch {
		case a.visFull:
			return nil, false
		case a.dj.asking != nil:
			a.cancelDJ()
			return nil, true
		case a.focus >= sideLists:
			return a.focusPanel(a.activeSide), true
		}
		return nil, true
	case "R":
		a.setNotice("Reading the library…")
		a.dj.list = djList{}
		return tea.Batch(a.openMusic(), fetchDJLibrary(0)), true
	case "x":
		if a.focus != djSets {
			return nil, false // it stops the video or the radio
		}
		if it := a.dj.sides[djSets].Selected(); it != nil {
			if a.dj.deleting = a.djSet(it.Value); a.dj.deleting != nil {
				a.popup = popupDeleteSet
			}
		}
		return nil, true
	case "c", "f", "o":
		return nil, true // of the lists of tracks
	}
	return a.handleDJAction(key)
}

func (a App) deleteSetPopup() panels.ConfirmDeleteSet {
	if a.dj.deleting == nil {
		return panels.ConfirmDeleteSet{}
	}
	return panels.ConfirmDeleteSet{Name: a.dj.deleting.Name, Saved: a.dj.deleting.Saved != ""}
}

func (a *App) handleDeleteSetKey(key string) tea.Cmd {
	set := a.dj.deleting
	switch key {
	case "y", "Y":
		a.popup, a.dj.deleting = popupNone, nil
		return a.deleteSet(set)
	case "n", "N", "esc", "q":
		a.popup, a.dj.deleting = popupNone, nil
	}
	return nil
}

// deleteSet forgets a set. If it is playing it goes on, and its playlist in
// Music, if it has one, stays.
func (a *App) deleteSet(set *config.DJSet) tea.Cmd {
	if set == nil {
		return nil
	}
	a.dj.sets = slices.DeleteFunc(slices.Clone(a.dj.sets), func(s *config.DJSet) bool { return s == set })
	a.dj.sides[djSets].SetItems(setItems(a.dj.sets))
	// Its card leaves the conversation, so that the keys do not act on it.
	a.dj.messages = slices.Clone(a.dj.messages)
	for i := range a.dj.messages {
		if a.dj.messages[i].set == set {
			a.dj.messages[i].set = nil
		}
	}
	a.dj.scroll = 0
	a.dj.revision++
	a.setNotice("Deleted " + set.Name)
	return a.saveDJSets()
}

// openDJSide asks for a vibe or for an artist, or shows a set made before.
func (a *App) openDJSide() tea.Cmd {
	it := a.dj.sides[a.focus].Selected()
	if it == nil {
		return nil
	}
	switch a.focus {
	case djVibes:
		return a.askDJ(djRequest{text: it.Label, asked: it.Value, button: true})
	case djTaste:
		return a.askDJ(djRequest{
			text:   "Around " + it.Value,
			asked:  "A set around " + it.Value + ": some of their songs, and others of my library that go well with them.",
			button: true,
		})
	}
	s := a.djSet(it.Value)
	if s == nil {
		return nil
	}
	if a.dj.asking != nil {
		a.setNotice("The DJ is still choosing: esc cancels")
		return nil
	}
	if a.lastSet() != s {
		a.djSay(djMessage{text: s.Message, set: s})
	}
	a.dj.scroll = 0
	return a.focusPanel(panelTracks)
}

// scrollDJ moves through the conversation.
func (a *App) scrollDJ(key string) {
	w, h := a.layout.mainW, a.layout.colsH
	limit := a.djChat().MaxScroll(w, h)
	switch key {
	case "up", "k":
		a.dj.scroll++
	case "down", "j":
		a.dj.scroll--
	case "pgup", "ctrl+u":
		a.dj.scroll += h / 2
	case "pgdown", "ctrl+d":
		a.dj.scroll -= h / 2
	case "home", "g":
		a.dj.scroll = limit
	case "end", "G":
		a.dj.scroll = 0
	}
	a.dj.scroll = clamp(a.dj.scroll, 0, limit)
}

// djChat is the conversation as it is shown.
func (a App) djChat() panels.DJChat {
	c := panels.DJChat{
		Ideas: a.dj.ideas, Idea: a.dj.idea, Scroll: a.dj.scroll,
		Focused: a.focus == panelTracks, Writing: a.djWriting(),
		Time: float64(a.tick) * 0.15,
	}
	if brain, ok := dj.Find(a.config.DJ.Brain); ok {
		c.Info = theme.Dim.Render(" " + brain.Label(a.config.DJ.Model) + " ")
	}
	welcome := "Hey! I choose songs from your library. Tell me what you are up to and I will mix something for it."
	if n := a.dj.songs; n > 0 {
		welcome = fmt.Sprintf("Hey! I know the %s songs of your library and what you play the most. Tell me what you are up to and I will mix something for it.", thousands(n))
	}
	c.Messages = append(c.Messages, panels.DJMessage{Text: welcome})

	last := a.lastSet()
	for i, m := range a.dj.messages {
		pm := panels.DJMessage{You: m.you, Text: m.text, Failed: m.failed}
		// A set can be in the conversation twice, opened again from the list.
		if m.set != nil {
			again := slices.ContainsFunc(a.dj.messages[i+1:], func(o djMessage) bool { return o.set == m.set })
			pm.Set = a.djCard(m.set, m.set == last && !again)
			if !again {
				pm.Set.Playing = a.setPlaying(m.set)
			}
		}
		c.Messages = append(c.Messages, pm)
	}

	if q := a.dj.asking; q != nil {
		now := time.Now()
		c.Time, c.Ideas = now.Sub(q.since).Seconds(), nil
		m := panels.DJMessage{Steps: []panels.DJStep{{Text: "Reading your library"}}, Left: "esc cancels"}
		if q.chat {
			m.Steps = []panels.DJStep{{Text: "Thinking", Detail: q.brain.Label(q.model)}}
		}
		if !q.choosing.IsZero() {
			m.Steps = []panels.DJStep{
				{Text: "Read your library", Detail: fmt.Sprintf("%s songs, %s plays", thousands(a.dj.songs), thousands(q.plays)), Done: true},
				{Text: "Choosing the songs", Detail: q.brain.Label(q.model)},
			}
			m.Left = a.djLeft(q, now) + " · esc cancels"
		}
		c.Messages = append(c.Messages, m)
	}
	return c
}

func (a App) djCard(s *config.DJSet, last bool) *panels.DJSet {
	card := &panels.DJSet{Name: s.Name, Last: last, Saved: s.Saved != ""}
	total := 0.0
	for _, x := range s.Songs {
		total += x.Duration
		card.Songs = append(card.Songs, panels.DJSong{Title: x.Name, Artist: x.Artist, Time: formatTime(x.Duration)})
	}
	songs := "songs"
	if len(s.Songs) == 1 {
		songs = "song"
	}
	card.Info = fmt.Sprintf("%d %s · %d min", len(s.Songs), songs, int(math.Round(total/60)))
	return card
}

// djLeft says how long the answer will take, from what the last ones took.
func (a App) djLeft(q *djAsking, now time.Time) string {
	usual := q.brain.Usual.Seconds()
	if s := a.config.DJ.Seconds[q.brain.Label(q.model)]; s > 0 {
		usual = s
	}
	took := now.Sub(q.choosing).Seconds()
	switch left := usual - took; {
	case left >= 1:
		return fmt.Sprintf("about %d s left", int(math.Round(left)))
	case left > -loadLate:
		return "almost ready"
	default:
		return fmt.Sprintf("taking longer than usual · %d s", int(took))
	}
}

// thousands writes 2341 as 2,341.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// djKey is what the chat depends on, see section.
type djKey struct {
	width, height, revision, scroll, idea int
	playing                               origin // its song, if it is of a set
	frame                                 int
	focused, writing                      bool
	input                                 string
}

// djLines renders the chat.
func (a App) djLines() []string {
	l := a.layout
	a.dj.input.Width = panels.DJInputWidth(l.mainW)
	// Here because the theme may change.
	a.dj.input.TextStyle, a.dj.input.PlaceholderStyle, a.dj.input.Cursor.Style = theme.Text, theme.Dim, theme.Red
	last := a.lastSet()
	var playing origin
	if o := a.playingOrigin(); o.ctx.kind == kindSet {
		if s := a.djSet(o.ctx.value); s != nil && a.setPlaying(s) > 0 {
			playing = o
		}
	}
	switch {
	case !a.djWriting():
		a.dj.input.Placeholder = "Press / to write"
	case last == nil:
		a.dj.input.Placeholder = "What are you up to?"
	case playing.ctx.value != last.ID:
		a.dj.input.Placeholder = "Ask for a change, or press enter to play the set"
	default:
		a.dj.input.Placeholder = "Ask for a change, or for something else"
	}

	key := djKey{
		l.mainW, l.colsH, a.dj.revision, a.dj.scroll, a.dj.idea,
		playing, 0, a.focus == panelTracks, a.djWriting(), a.dj.input.View(),
	}
	switch {
	case a.dj.asking != nil:
		key.frame = int(time.Since(a.dj.asking.since) * 30 / time.Second)
	case playing.index > 0 && a.isPlaying():
		key.frame = a.tick
	}
	return a.cache.dj.get(key, func() []string {
		chat := a.djChat()
		chat.Input = a.dj.input.View()
		return fitLines(chat.Render(l.mainW, l.colsH), l.mainW, l.colsH)
	})
}
