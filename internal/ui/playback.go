package ui

import (
	"math/rand"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebasreateguib/mixtui/internal/config"
	"github.com/sebasreateguib/mixtui/internal/models"
)

const (
	// queueAhead is how many upcoming tracks Up Next lists, and queueBehind
	// how many of those that came before the current one.
	queueAhead  = 30
	queueBehind = 30

	// advanceBefore is how long before the end of a track the next one is
	// started. It covers the time Music takes to report the position and to
	// obey; otherwise Music moves on by itself, to a track of its own choice.
	advanceBefore = 800 * time.Millisecond

	// endMargin is how close to its end a track has to be for a change to count
	// as Music moving on by itself. It is the longest crossfade Music offers.
	endMargin = 12 * time.Second

	// stalePosition is the age from which a reported position is not trusted.
	stalePosition = 3 * time.Second
)

// Music does not tell scripts what it will play next, and what follows a track
// started by a script is often one of Autoplay's suggestions. Up Next therefore
// comes from the playback context: the list the current track was started from,
// with the app's own order when shuffled. The app starts each track of it.
// Without a context, the tracks that follow in Music's playlist are shown.

// setPlaybackContext makes ctx the list that is playing, from the 1-based index
// (0 if it is not known yet).
func (a *App) setPlaybackContext(ctx trackContext, index int) {
	if !a.hasContext() {
		// Until now Music was in charge: keep its setting.
		a.playbackShuffleOn = a.nowPlaying.ShuffleEnabled
	}
	a.playback = ctx
	a.playbackTrackIndex = index
	a.playbackOrder = nil
	a.expected = models.Track{}
	a.rebuildPlaybackOrder()
}

func (a App) hasContext() bool { return a.playback.kind != "" }

// hasContextualPlayback reports whether the current track is in the context.
func (a App) hasContextualPlayback() bool {
	return a.hasContext() && a.playbackTrackIndex > 0
}

func (a App) playbackTracks() []models.Track { return a.trackCache[a.playback] }

// rebuildPlaybackOrder shuffles the context, starting with the current track.
func (a *App) rebuildPlaybackOrder() {
	a.playbackOrder = nil
	a.playbackOrderPos = 0
	count := len(a.playbackTracks())
	if !a.playbackShuffleOn || a.playbackTrackIndex < 1 || a.playbackTrackIndex > count {
		return
	}
	order := []int{a.playbackTrackIndex}
	for _, i := range rand.Perm(count) {
		if i+1 != a.playbackTrackIndex {
			order = append(order, i+1)
		}
	}
	a.playbackOrder = order
}

// syncPlaybackPosition moves the context to the track with that index.
func (a *App) syncPlaybackPosition(index int) {
	a.playbackTrackIndex = index
	// Outside of the list, keep the order to come back to it.
	if !a.playbackShuffleOn || index < 1 {
		return
	}
	if pos := slices.Index(a.playbackOrder, index); pos >= 0 {
		a.playbackOrderPos = pos
		return
	}
	a.rebuildPlaybackOrder()
}

// step returns the index of the track delta positions away, 0 if there is none.
func (a App) step(delta int) int {
	if a.playbackShuffleOn && len(a.playbackOrder) > 0 {
		if pos := a.playbackOrderPos + delta; pos >= 0 && pos < len(a.playbackOrder) {
			return a.playbackOrder[pos]
		}
		return 0
	}
	if index := a.playbackTrackIndex + delta; index >= 1 && index <= len(a.playbackTracks()) {
		return index
	}
	return 0
}

// playIndex plays a track of the context.
func (a *App) playIndex(index int) tea.Cmd {
	a.syncPlaybackPosition(index)
	a.jumpedAt = time.Now()
	a.ownAt = time.Time{} // not until Music is on the new one
	if tracks := a.playbackTracks(); index <= len(tracks) {
		a.expected = tracks[index-1]
	}
	return tea.Batch(
		a.playAt(index),
		a.refreshQueue(),
	)
}

func (a *App) nextCmd() tea.Cmd {
	if !a.hasContextualPlayback() {
		return doNext()
	}
	if index := a.step(1); index > 0 {
		return a.playIndex(index)
	}
	a.setNotice("End of the list")
	return nil
}

func (a *App) prevCmd() tea.Cmd {
	if !a.hasContextualPlayback() {
		return doPrev()
	}
	if index := a.step(-1); index > 0 {
		return a.playIndex(index)
	}
	return a.playIndex(a.playbackTrackIndex) // start over
}

// endsWithin reports whether the current track, if the app started it, is at
// most margin away from its end.
func (a App) endsWithin(margin time.Duration, now time.Time) bool {
	np := a.nowPlaying
	if !a.hasContextualPlayback() || !a.isPlaying() ||
		np.RepeatMode == models.RepeatOne || np.Track.Duration <= 0 {
		return false
	}
	// Leave alone what the user plays from Music itself.
	if a.expected.Name == "" || !np.Track.Same(a.expected) {
		return false
	}
	age := now.Sub(a.nowPlayingAt)
	left := time.Duration((np.Track.Duration-np.Position)*float64(time.Second)) - age
	return age <= stalePosition && left <= margin
}

// following returns the index of the track to play when the current one ends,
// 0 at the end of the list.
func (a App) following() int {
	if index := a.step(1); index > 0 {
		return index
	}
	if a.nowPlaying.RepeatMode != models.RepeatAll || len(a.playbackTracks()) < 2 {
		return 0
	}
	if a.playbackShuffleOn && len(a.playbackOrder) > 0 {
		return a.playbackOrder[0]
	}
	return 1
}

// advanceCmd starts the next track when the current one is about to end. It
// returns nil the rest of the time.
func (a *App) advanceCmd(now time.Time) tea.Cmd {
	// The position of the previous track can still arrive after advancing, and
	// a list can have the same track twice in a row.
	if now.Sub(a.advancedAt) < stalePosition || !a.endsWithin(advanceBefore, now) {
		return nil
	}
	index := a.following()
	if index == 0 {
		a.expected = models.Track{}
		return nil
	}
	a.advancedAt = now
	return a.playIndex(index)
}

// takeBackCmd is for when Music left the current track for another one: before
// the app did, because of a crossfade or a slow reply, or because it was told to
// skip it from outside of the app. It returns nil if the app does not have to
// correct it.
func (a *App) takeBackCmd(fresh models.NowPlaying, now time.Time) tea.Cmd {
	margin := endMargin
	if fresh.Track.Name == "" { // stopped, or it did not answer
		margin = advanceBefore
	}
	index := 0
	if fresh.State != models.StatePaused && a.endsWithin(margin, now) {
		index = a.following()
	} else {
		index = a.skippedTo(fresh, now)
	}
	if index == 0 || index > len(a.playbackTracks()) {
		return nil
	}
	if next := a.playbackTracks()[index-1]; fresh.Track.Same(next) {
		a.expected = next // Music agrees
		a.syncPlaybackPosition(index)
		return nil
	}
	a.advancedAt = now
	return a.playIndex(index)
}

// The menu bar, the lock screen, headphones and other apps tell Music itself to
// skip a track, and nothing says that they did. The app sees the result, a track
// that it did not start, and answers with the one of the list.

// startOfTrack is the position, in seconds, up to which a track has just started.
const startOfTrack = 1.5

// skippedTo returns the index of the track that Music was told to skip to, 0 if
// it was not that.
func (a App) skippedTo(fresh models.NowPlaying, now time.Time) int {
	// With Music in front, it is the user who chose the track there.
	if fresh.Track.Name == "" || fresh.MusicInFront || a.radioActive() || a.ytActive() ||
		!a.hasContextualPlayback() || a.expected.Name == "" || fresh.Track.Same(a.expected) {
		return 0
	}
	// Music may say nothing for a moment while it changes tracks.
	if a.ownAt.IsZero() || now.Sub(a.ownAt) > stalePosition {
		return 0
	}
	tracks := a.playbackTracks()
	is := func(index int) bool {
		return index > 0 && index <= len(tracks) && fresh.Track.Same(tracks[index-1])
	}
	next, previous := a.following(), a.step(-1)
	if is(next) {
		return next
	}
	if is(previous) {
		return previous
	}
	return next
}

// restarted reports whether Music was told to go to the previous track, which it
// does by starting the current one over.
func (a App) restarted(fresh models.NowPlaying, now time.Time) bool {
	was := a.nowPlaying
	if !a.hasContextualPlayback() || a.expected.Name == "" || !fresh.Track.Same(a.expected) ||
		fresh.MusicInFront || a.radioActive() || a.ytActive() ||
		fresh.State != models.StatePlaying || was.State != models.StatePlaying {
		return false
	}
	// Not if it was the app, nor if the track came to its end and repeats.
	if now.Sub(a.jumpedAt) < stalePosition || fresh.RepeatMode == models.RepeatOne ||
		was.Track.Duration-was.Position <= endMargin.Seconds() {
		return false
	}
	return was.Position > startOfTrack*2 && fresh.Position <= startOfTrack
}

// playPreviousCmd plays the previous track, if the list has one.
func (a *App) playPreviousCmd() tea.Cmd {
	index := a.step(-1)
	if index == 0 {
		return nil // it already started over
	}
	a.advancedAt = time.Now()
	return a.playIndex(index)
}

// refreshQueue updates Up Next, with a command if something has to be fetched.
func (a *App) refreshQueue() tea.Cmd {
	a.queueSeq++ // whatever is being fetched is outdated
	if !a.hasContextualPlayback() {
		return fetchQueue(a.queueSeq)
	}
	tracks := a.playbackTracks()
	if tracks == nil {
		return fetchTracks(a.playback) // see receiveTracks
	}

	var queue []models.QueueTrack
	for d := -queueBehind; d <= queueAhead; d++ {
		index := a.step(d)
		if index < 1 || index > len(tracks) {
			if d < 0 {
				continue // before the start of the list
			}
			break
		}
		queue = append(queue, models.QueueTrack{Index: index, Track: tracks[index-1], IsCurrent: d == 0})
	}
	a.queue.SetTracks(queue, "")
	return nil
}

// receiveQueue shows what follows in Music's playlist.
func (a *App) receiveQueue(msg queueMsg) {
	if msg.seq != a.queueSeq || a.hasContextualPlayback() {
		return
	}
	if a.nowPlaying.ShuffleEnabled && len(msg.tracks) > 1 {
		current := slices.DeleteFunc(slices.Clone(msg.tracks), func(qt models.QueueTrack) bool { return !qt.IsCurrent })
		a.queue.SetTracks(current, "Shuffled by Music, which does not share its order")
		return
	}
	a.queue.SetTracks(msg.tracks, "")
}

// locatePlaying finds the current track in the context and updates Up Next.
func (a *App) locatePlaying() tea.Cmd {
	tracks, ok := a.trackCache[a.playback]
	if !ok {
		return fetchTracks(a.playback) // see receiveTracks
	}
	track := a.nowPlaying.Track
	index := a.playbackTrackIndex
	// A track can be more than once in a playlist: prefer where we are.
	if index < 1 || index > len(tracks) || !tracks[index-1].Same(track) {
		index = slices.IndexFunc(tracks, track.Same) + 1
	}
	a.syncPlaybackPosition(index)
	return a.refreshQueue()
}

// playInMusicsPlaylist makes the playlist Music is playing the context, and
// plays msg.play from it.
func (a *App) playInMusicsPlaylist(msg currentContextMsg) tea.Cmd {
	if a.hasContextualPlayback() { // something was played meanwhile
		return nil
	}
	qt := *msg.play
	index := qt.Index
	if index < 1 || index > len(msg.tracks) || !msg.tracks[index-1].Same(qt.Track) {
		index = slices.IndexFunc(msg.tracks, qt.Track.Same) + 1
	}
	if index == 0 { // not a playlist the app can read
		return doPlayInCurrentPlaylist(qt.Index)
	}
	a.trackCache[msg.ctx] = msg.tracks
	a.setPlaybackContext(msg.ctx, 0)
	return a.playIndex(index)
}

// rememberPlayback saves the track the app is playing and its list, for
// resumePlayback.
func (a *App) rememberPlayback(track models.Track) tea.Cmd {
	from := a.playingOrigin().ctx
	if from.kind == "" {
		return nil
	}
	playing := &config.Playing{
		Kind: from.kind, Value: from.value,
		Name: track.Name, Artist: track.Artist, Album: track.Album,
	}
	if a.config.Playing != nil && *a.config.Playing == *playing {
		return nil
	}
	a.config.Playing = playing
	return a.saveConfig()
}

// resumePlayback takes over again the list the app was playing before it was
// closed, if Music is still on the track the app started.
func (a *App) resumePlayback(track models.Track) {
	p := a.config.Playing
	if p == nil || !track.Same(models.Track{Name: p.Name, Artist: p.Artist, Album: p.Album}) {
		return
	}
	ctx := trackContext{p.Kind, p.Value}
	if ctx.kind == kindSet { // Music knows nothing about it
		set := a.djSet(ctx.value)
		if set == nil {
			return
		}
		a.trackCache[ctx] = setTracks(set)
	}
	a.setPlaybackContext(ctx, 0) // see locatePlaying
	a.expected = track
}

// toggleShuffle turns shuffle on or off. Without a context it first adopts the
// playlist Music is playing, so that the order is known.
func (a *App) toggleShuffle() tea.Cmd {
	on := !a.nowPlaying.ShuffleEnabled
	if a.hasContextualPlayback() {
		return a.setShuffle(on)
	}
	return fetchCurrentContext(currentContextMsg{shuffle: on})
}

func (a *App) setShuffle(on bool) tea.Cmd {
	a.playbackShuffleOn = on
	a.nowPlaying.ShuffleEnabled = on
	a.syncNowPlayingPanel()
	a.expected = a.nowPlaying.Track
	a.rebuildPlaybackOrder()
	return tea.Batch(doSetShuffle(on), a.refreshQueue())
}

// receiveCurrentContext finishes toggleShuffle and playQueued.
func (a *App) receiveCurrentContext(msg currentContextMsg) tea.Cmd {
	if msg.play != nil {
		return a.playInMusicsPlaylist(msg)
	}
	if a.hasContextualPlayback() { // something was played meanwhile
		return a.setShuffle(msg.shuffle)
	}
	index := slices.IndexFunc(msg.tracks, a.nowPlaying.Track.Same) + 1
	if index == 0 {
		a.nowPlaying.ShuffleEnabled = msg.shuffle
		a.playback = trackContext{}
		return tea.Batch(doSetShuffle(msg.shuffle), a.refreshQueue())
	}
	a.trackCache[msg.ctx] = msg.tracks
	a.setPlaybackContext(msg.ctx, index)
	return a.setShuffle(msg.shuffle)
}
