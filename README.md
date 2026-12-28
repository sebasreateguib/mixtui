<p align="center">
  <img src="assets/logo.svg" alt="mixtui" width="560">
</p>

> **macOS only** — mixtui controls the Music app of the Mac, so it does not work on Linux or Windows.

> **No Apple Music? No problem** — YouTube and the radio work on their own. mixtui asks what to open with the first time, and does not open Music until you go to it.

A terminal player for macOS, built with Go, with three modes: **Apple Music**, to browse your library and control playback with real album art and a visualizer that follows the actual sound, **YouTube**, to search and watch videos right in the terminal, and **Radio**, to listen to stations from all over the world. Press `y` for YouTube and `b` for the radio; the same key goes back to Apple Music. And with `d`, the **Super DJ** makes sets from your own library: you tell it what you are up to, and an AI chooses the songs.

Tested and fully working in **Ghostty** and **Kitty**: both get every feature, including the real album art and the YouTube video.

![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?style=flat&logo=go)
![Platform](https://img.shields.io/badge/Platform-macOS-lightgrey?style=flat&logo=apple)
![Terminals](https://img.shields.io/badge/Works%20in-Ghostty%20%7C%20Kitty-8A2BE2?style=flat)
![Status](https://img.shields.io/badge/Status-In%20Development-orange?style=flat)

<p align="center">
  <img src="assets/demo.gif" alt="mixtui playing Apple Music with lyrics, themes and visualizers, a YouTube video in the terminal, and the Super DJ making a set" width="960">
</p>

## Demos

### Apple Music

Browse the library, filter it, change the theme and the visualizer, and follow the lyrics.

https://github.com/user-attachments/assets/abe3d490-c1c0-4dfd-9af7-9e8be7d7f6ce

### Animated covers

The albums that have an animated cover in Apple Music show it moving, in Ghostty and Kitty. Press `i` to go from pixelated to photo to animated.

<p align="center">
  <img src="assets/animated-covers.gif" alt="The Now Playing panel of mixtui with the covers of three albums moving" width="900">
</p>

### Super DJ

Say what you want to hear, and an AI makes a set from your own library.

https://github.com/user-attachments/assets/344c72d8-2251-453b-94b7-b625d69f023e

### YouTube

Music videos right in the terminal, in their panel or in full screen.

https://github.com/user-attachments/assets/993130d4-4115-4268-8582-1cb74ca758a2

## Features

### Apple Music mode

**Library**

- **Panel layout** — Playlists, Artists, Albums, Tracks and Up Next on one screen, with a live preview of whatever is selected
- **Full library browsing** — every song, playlist, artist and album, without paging
- **Search** — find songs by title, artist or album (up to 30 results)
- **Filter** — narrow the tracks shown by title, artist or album (`f` in Tracks)

**Playback**

- **Plays the whole list** — the player starts each track of the list you chose, so Music does not switch to Autoplay after the first one
- **Up Next** — the next 30 tracks of the list you are playing, and up to 30 that came before; press `Enter` on any of them to jump there
- **Picks up where it left off** — if you close the player and open it again while its track is still playing, it goes on with the same list
- **Shuffle & repeat** — a shuffle order of its own, so Up Next shows what really comes next; repeat off / all / one
- **Light on the CPU** — a single AppleScript process answers every poll, and panels are only rebuilt when something in them changes

**Looks**

- **Now Playing** — cover, title, artist, album and an audio format badge
- **Album art** — drawn with Unicode blocks in any terminal, or as the real cover in Ghostty and Kitty (press `i`; the choice is remembered)
- **Animated covers** — press `i` once more and the albums that have an animated cover in Apple Music show it moving, in Ghostty and Kitty; the rest keep the photo, and the top of the panel says which one you are seeing. It stops while the song is paused. To find it, mixtui asks Apple's public pages for the song, the artist and the album, only in this mode. It is not an official feature of Apple, so it may stop working one day
- **Visualizer** — driven by the real audio output through [cava](https://github.com/karlstav/cava), at 60 fps, in nine styles that take the colors of the theme (press `v`; the choice is remembered):

  | Style | Look |
  |-------|------|
  | Cava | Classic spectrum bars |
  | BarGraph | Wide bars in a gradient, with the frequency under each |
  | HeadUnit | A car-stereo spectrum mirrored around a center line |
  | AnalogVu | Two needle meters over a dB scale, with a red zone |
  | Winamp | The pixel spectrum of old, with floating peak caps |
  | Outrun | A synthwave scene: a striped sun that reacts to the bass, a neon mountain ridge and a scrolling grid |
  | RackEq | A rack equalizer of LED segments |
  | RedSector | Wireframe bars tumbling in front of a starfield, after an Amiga demo |
  | YinYang | Two koi circling a lotus that opens with the bass, or swimming along a wave in the small panel |

- **Full screen visualizer** — press `z` and it grows from its panel to the whole window, and back
- **Themes** — press `t` to see each one as you move through the list, and `Enter` to keep it: Default (the colors of your terminal), Catppuccin, Hackerman, Kanagawa, Matte Black, Neon Blade Runner and Tokyo Night

### YouTube mode

**Search and browse**

- **Search YouTube** — press `y`, then `/`; no account or API key
- **Results with details** — duration, views and a ✓ for verified channels
- **Searches, Channels and History** — your past searches (with a filter, `f`), the channels of the results to narrow them down, and the videos you played; kept between runs

**Watching**

- **The video inside the terminal** — in Ghostty and Kitty; other terminals play the audio only
- **Up to 1080p** — chosen from the size of the picture, with 1080p kept for the full screen, or set with `o`: auto, 360p, 540p, 720p, 1080p (remembered)
- **Smooth playback** — up to 30 fps, each frame shown on a steady clock
- **Full screen video** — press `z` and the video grows to the whole window, and back
- **Plays the rest of the list** — the results after the video play next, and Up Next shows them

**Playback and info**

- **Same controls** — pause, next/previous, volume and the progress bar act on the video while one is loaded
- **Repeat** — press `r`, or click `↺` in the player bar, and the video starts over when it ends; the bar says `On repeat` meanwhile
- **Most replayed parts** — the progress bar shows the video's heatmap, where it has one
- **Now Playing** — the thumbnail, cropped square like an album cover, with the channel, subscribers, views, likes and upload date
- **Quick to start again** — the streams of the latest videos are kept while they work, so playing one again starts at once
- **Instant pause and seek** — a video is saved to a temporary cache while it plays, so moving through it or playing it again does not wait for the network. It keeps the latest ones, up to 1 GB, and removes the rest by itself; videos over 250 MB, such as concerts, are streamed instead
- **Works with Bluetooth headphones** — the sound keeps playing on AirPods after a pause, a seek or a change of quality
- **A loader that knows** — while a video starts, a bar shows the step it is at and about how long is left; the estimate learns from your own connection

### Radio mode

- **Thousands of stations** — press `b`; they come from [Radio Browser](https://www.radio-browser.info), a free directory, with no account or API key
- **Top stations** — the radio opens on the 200 stations with the most votes in the directory, from all over the world
- **Countries and Genres** — more than 200 countries and 74 genres, with up to 200 stations each, also the most voted first; type in their filter (`f`) to get there faster, or any other tag of the directory in Genres
- **Search** — find stations by name (`/`)
- **Favorites** — press `f` on a station to keep it, and again to remove it
- **What is playing** — the song and the artist, when the station sends them
- **An old radio in Now Playing** — in place of the cover: its needle slides to each station (to its real frequency, when the name has it) and its speaker moves with the bass
- **Same controls** — pause, next/previous station and volume act on the radio while a station is loaded, and the visualizer follows it. Radio is live: after a pause it goes on from what is on the air
- **Keeps playing while you browse** — going back to Apple Music with `b` does not stop the station; `x` does, and so does playing a track or a video
- **Reconnects by itself** — when a station cuts, it is tried again a few times

### Super DJ

- **A chat that makes sets** — press `d` and write what you want, in your language: "something calm to study", "only the 90s", "more upbeat". It remembers the conversation, so you can ask for changes
- **Only your music** — it chooses from your Apple Music library, knowing what you play the most, what you have forgotten and your favorites; songs you do not have are never in a set
- **You decide what happens** — `Enter` plays the set, `Ctrl+A` puts it after the current song, and `Ctrl+S` saves it as a playlist in Music. Nothing starts by itself
- **Vibes, Past sets and Your taste** — requests of one key, the sets it made before (kept between runs) and sets around the artists you play the most
- **Uses the AI you already have** — [Claude Code](https://claude.com/claude-code) or [Codex](https://developers.openai.com/codex), with your own account and no API key. It asks which one the first time (`Ctrl+G` changes it), and uses it only when you ask for something
- **Only a DJ** — it talks about music and nothing else: no code, no homework
- **Easy on your plan** — the list of your library goes only with the requests that need it, not with a "hello", and Claude reuses it from one message to the next
- **Private** — the AI gets the list of your library (titles, artists, genres, years, plays) and what you write in the chat. It runs without any tool: it cannot read your files or run commands

### All modes

- **Lyrics** (not for the radio) — press `L` and the lyrics of the song take the place of Up Next; `L` again brings Up Next back. Synced lyrics follow the song, with the line being sung highlighted in the middle; plain ones scroll. They come from [LRCLIB](https://lrclib.net) (free, no account), and are looked for only while shown
- **Seek with the mouse** (not for the radio) — click or drag the progress bar to restart or jump to any moment
- **Volume control** — in steps of 5 %
- **Opens with what you use** — Apple Music, YouTube or the radio: it asks the first time, and `m` changes it. Music is opened, hidden, only when you go to your library or to the Super DJ
- **Adapts to the terminal** — from 60×16 cells up

<br/>

## Requirements

- **macOS**, whose **Music** app is controlled through AppleScript. There is no version for Linux or Windows. Apple Music mode and the Super DJ need songs in your library; YouTube and the radio do not
- **Go 1.24+** to build, and the Xcode Command Line Tools (`xcode-select --install`) for the media keys
- A terminal with **true color** support. **Ghostty** and **Kitty** are tested and support everything; others (iTerm2, Warp, etc.) work without the photo artwork and the video
- **cava 1.0+** for the visualizer — optional, needs macOS 14.2+

```bash
brew install cava
```

- **yt-dlp** and **ffmpeg** for YouTube, and **ffmpeg** alone for the radio and the animated covers — optional

```bash
brew install yt-dlp ffmpeg
```

- **Claude Code** or **Codex**, logged in, for the Super DJ — optional

The YouTube video is drawn with the Kitty graphics protocol, so it shows in **Ghostty** and **Kitty** (not inside tmux or another multiplexer). In other terminals the audio still plays. If YouTube stops working after a change on its side, update yt-dlp with `brew upgrade yt-dlp`.

### Permissions

macOS asks for the first two when they are needed; the third one is optional and you add it yourself. All can be changed in *System Settings → Privacy & Security*:

| Permission | Where | Needed for |
|------------|-------|------------|
| Control Music | *Automation* | Apple Music mode and the Super DJ |
| Record system audio | *Screen & System Audio Recording* | The visualizer |
| Accessibility | *Accessibility* | The media keys (`F7` `F9`) following the list of the player |

Grant them to your terminal. cava reads the system output directly, with no virtual audio device, and your own cava configuration is not used or changed.

<br/>

## Getting Started

With [Homebrew](https://brew.sh), which also installs cava, yt-dlp and ffmpeg:

```bash
brew install sebasreateguib/tap/mixtui
```

Then open it from any folder:

```bash
mixtui
```

Or build it from the source:

```bash
git clone https://github.com/sebasreateguib/mixtui.git
cd mixtui

go build -o mixtui .
./mixtui
```

Or without keeping a binary:

```bash
go run .
```

If Music is closed, the player shows the MIXTUI banner while it opens Music in the background, with no window. If it is already open, you go straight in.

<br/>

## How playback works

Music does not let other apps read its queue, and after a track started by a script it goes on with Autoplay instead of the rest of the list. So the player keeps the list itself: it shows it in Up Next and starts each track just before the previous one ends.

The previous and next keys of the keyboard (`F7` `F9`) follow that list too, from any app, while it is playing. macOS would give them to Music, so the player takes them first, which needs your terminal to be allowed in *Accessibility*; it listens only to the media keys, never to what you type. While nothing of the player is playing, they work as always.

Skipping from anywhere else (the menu bar, the lock screen, another app) tells Music directly. The player notices it and answers with the next or the previous track of the list, so for a moment you may hear the one Music chose. It leaves alone what you choose in the window of Music, while that is the app in front.

This only works while the player is open. If you quit it, Music finishes the current track and then plays Autoplay suggestions. Open the player again before the track ends and it takes the list back over.

Tracks you play from the Music app itself are left to Music. Up Next then shows the playlist Music is playing, and pressing `Enter` on one of its tracks hands that playlist to the player.

<br/>

## Keybindings

Press `?` in the player to see them all.

**Panels**

| Key | Action |
|-----|--------|
| `1` – `5` | Focus Playlists / Artists / Albums / Tracks / Up Next |
| `←` `→` / `h` `l` / `Tab` `Shift+Tab` | Previous / next panel |
| `Enter` | Open the selection / play the track (also in Up Next) |
| `Esc` | Back to the list on the left |

**Lists**

| Key | Action |
|-----|--------|
| `↑` `↓` / `j` `k` | Move |
| `PgUp` `PgDn` / `Ctrl+U` `Ctrl+D` | Move a page |
| `g` `G` / `Home` `End` | First / last |
| `c` | Go to the track that is playing |
| `f` | Filter the tracks by title, artist or album (in Tracks) |

**Playback**

| Key | Action |
|-----|--------|
| `Space` | Play / pause |
| `n` `p` | Next / previous track |
| `+` `-` | Volume |
| `s` | Shuffle |
| `r` | Repeat: off / all / one |

**Other**

| Key | Action |
|-----|--------|
| `/` | Search the library |
| `L` | Switch Up Next / lyrics (`↑` `↓` scroll plain lyrics while focused) |
| `i` | Album art: pixelated / photo / animated (the last two in Ghostty and Kitty only) |
| `v` | Next visualizer style |
| `z` / `Esc` | Visualizer full screen / back |
| `t` | Choose the theme (`↑` `↓` preview, `Enter` keep, `Esc` cancel) |
| `m` | Choose what mixtui opens with: Apple Music, YouTube or the radio |
| `R` | Refresh the library |
| `y` | Show YouTube / back to Apple Music |
| `b` | Show the radio / back to Apple Music |
| `d` | Show the Super DJ / back to Apple Music |
| `?` | Help |
| `q` / `Ctrl+C` | Quit |

**YouTube** (after `y`)

| Key | Action |
|-----|--------|
| `/` | Search YouTube |
| `Enter` | Play the video, then the results after it |
| `1` `2` `3` | Searches / Channels / History |
| `f` | Filter the searches (in Searches) |
| `Space` `n` `p` `+` `-` | Pause, next / previous, volume, while a video is loaded |
| `r` | Repeat the video / off (or click `↺` in the player bar) |
| `o` | Video quality: auto / 360p / 540p / 720p / 1080p |
| `z` / `Esc` | Video full screen / back |
| `x` | Stop the video |

**Radio** (after `b`)

| Key | Action |
|-----|--------|
| `/` | Search stations by name |
| `Enter` | Play the station, or open the country or genre |
| `1` `2` `3` | Favorites / Countries / Genres |
| `f` | Add the station to the favorites, or remove it; in Countries and Genres, filter the list |
| `Space` `n` `p` `+` `-` | Pause, next / previous, volume, while a station is loaded |
| `R` | Refresh the stations |
| `x` | Stop the radio |

**Super DJ** (after `d`)

| Key | Action |
|-----|--------|
| `Enter` | Send what you wrote, or play the set when the box is empty |
| `Tab` | Go through the ideas to ask for |
| `Ctrl+A` | Add the set after the current song |
| `Ctrl+S` | Save the set as a playlist in Music |
| `Ctrl+G` | Choose the AI and its model |
| `↑` `↓` | Scroll the conversation |
| `Esc` | Cancel the request, or leave the box so that the other keys work |
| `/` | Write again |
| `1` `2` `3` | Vibes / Past sets / Your taste (outside the box) |
| `x` | Delete the selected set (in Past sets); it asks first |

Only one thing plays at a time: starting a video or a station pauses Music, and playing a track from the library stops them.

### Mouse

| Action | Effect |
|--------|--------|
| Click the progress bar | Jump to that moment (the left end restarts the song) |
| Drag the progress bar | Preview the time; the song jumps when you release |
| Wheel | Move in the focused list |

To select text with the mouse, hold `Shift` while dragging (`Option` in iTerm2).

<br/>

## Terminal size

| Size | What is shown |
|------|---------------|
| 100 columns or more | Everything: lists, Tracks, Now Playing and Up Next |
| Wide, with few rows | The same, with the video next to the results, and the text next to the artwork |
| 60 – 99 columns, 32 rows or more | Everything too, with Now Playing and Up Next in a strip below the rest |
| 60 – 99 columns, less than 32 rows | Now Playing is hidden, and Up Next (`5`) replaces Tracks while focused |
| 24 rows or more | The visualizer |
| Less than 60×16 | A message asking for more room |

<br/>

## Troubleshooting

| Problem | Solution |
|---------|----------|
| `cava not found` in the visualizer | `brew install cava` |
| `No audio captured` in the visualizer | Allow your terminal under *Screen & System Audio Recording*, then restart it |
| `Photo artwork needs Ghostty or Kitty` | Photo mode needs one of those terminals, and not inside tmux or another multiplexer |
| A cover does not move in animated mode | Not every album has an animated cover; the ones that do may take some seconds the first time |
| `YouTube needs yt-dlp and ffmpeg` | `brew install yt-dlp ffmpeg` |
| YouTube shows `Loading…` and then an error | Update yt-dlp: `brew upgrade yt-dlp` |
| `The radio needs ffmpeg` | `brew install ffmpeg` |
| A station does not start | It may be off the air: press `n` for the next one, or `Space` to try again |
| The Super DJ says `you are not logged in` | Run `claude` or `codex` once in a terminal and log in |
| `Music did not answer` | Check that Music is open and that *Automation* is allowed, then press `R` |
| Up Next says `Shuffled by Music` | Music does not tell apps its own shuffle order. Play a track from the player, or toggle shuffle with `s` |
| An Autoplay song plays instead of the next one in the list | The player was closed when the track ended. Keep it open, or open it again before the track ends |

<br/>

## Project Structure

```
.
├── main.go                  # Entry point
├── splash.go                # Banner while Music opens
└── internal/
    ├── applescript/         # macOS AppleScript bridge (playback, library queries)
    ├── artwork/             # Real album art and video frames (Kitty graphics protocol)
    ├── audio/               # Sound output shared by YouTube and the radio (ffmpeg)
    ├── cava/                # cava child process (real audio levels)
    ├── config/              # Saved preferences, history, favorites and the list being played
    ├── dj/                  # Super DJ: asks Claude Code or Codex for the songs of a set
    ├── lyrics/              # Lyrics from LRCLIB, LRC parsing, title cleaning
    ├── mediakeys/           # Previous and next keys of the keyboard
    ├── models/              # Shared data types (Track, Playlist, NowPlaying, etc.)
    ├── motion/              # Animated album covers: finding, keeping and playing them
    ├── musicwatch/          # Announcements of Music when it changes tracks
    ├── radio/               # Station directory (Radio Browser), streams and playback
    ├── tempfile/            # Temporary files, and cleanup of those a crash left
    ├── youtube/             # YouTube search (yt-dlp), playback (ffmpeg), video cache, thumbnails
    └── ui/                  # TUI layout and rendering
        ├── app.go           # Main Bubble Tea model (Update loop, View)
        ├── keys.go          # Keybindings
        ├── start.go         # What it opens with, and opening Music when it is wanted
        ├── commands.go      # Calls to Music
        ├── playback.go      # Playback context, shuffle order and Up Next
        ├── seek.go          # Mouse: seeking and the wheel
        ├── dj.go            # Super DJ: the chat, its sets and how they play
        ├── lyrics.go        # Lyrics panel: fetching and following the song
        ├── layout.go        # Panel sizing
        ├── statusbar.go     # Player bar and bottom line
        ├── viewcache.go     # Redraws only what changed
        ├── theme/           # Colors and themes
        └── panels/          # Frame, lists, now playing, visualizer, popups
```

Preferences, and the list the player was last playing, are stored in `~/Library/Application Support/mixtui/config.json`, and the favorite stations next to it, in `radio_favorites.json`, and the sets of the Super DJ, in `dj_sets.json`. The animated covers are kept in `~/Library/Caches/mixtui/covers`, up to 200 MB.

The YouTube videos played lately are kept in `~/Library/Caches/mixtui/videos`, up to 1 GB: the ones not played for the longest are removed first, and one you leave before it has arrived whole is not kept. To change the limit, set `"video_cache_mb"` in `config.json` while mixtui is closed, for example `"video_cache_mb": 500`; `0` turns the cache off and empties it. The folder can be deleted at any time.

Run the tests with:

```bash
go test ./...
```

<br/>

## Built With

| Project | Purpose |
|---------|---------|
| [Bubble Tea](https://github.com/charmbracelet/bubbletea) | TUI framework (Elm-like architecture) |
| [Lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling |
| [Bubbles](https://github.com/charmbracelet/bubbles) | Text input |
| [x/ansi](https://github.com/charmbracelet/x) | Measuring and cutting styled text |
| [cava](https://github.com/karlstav/cava) | Audio analysis for the visualizer |
| [Radio Browser](https://www.radio-browser.info) | The directory of radio stations |
| [cliamp](https://github.com/bjarneo/cliamp) | The palettes of the themes, the RedSector and YinYang visualizers and the idea of the radio (MIT, © Bjarne Øverli) |

<br/>

## Next up

- [ ] Queue editing (reorder / remove tracks)
- [ ] Playlist creation / management
- [ ] Support for [Cider](https://cider.sh), the Apple Music client
- [ ] Support for [Navidrome](https://www.navidrome.org), to play the music of your own server

<br/>

## License

MIT — see `LICENSE` for details, and `THIRD_PARTY_LICENSES` for the code from other projects.
