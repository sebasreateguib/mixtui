package lyrics

import "testing"

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Bohemian Rhapsody":                            "Bohemian Rhapsody",
		"Bohemian Rhapsody (Official Video)":           "Bohemian Rhapsody",
		"Song [Official Music Video] (HD)":             "Song",
		"Song (Lyrics)":                                "Song",
		"Song [Lyric Video]":                           "Song",
		"Song ft. Someone Else":                        "Song",
		"Song feat. Someone (Official Audio)":          "Song",
		"Song (feat. Someone)":                         "Song",
		"Song - Remastered 2011":                       "Song",
		"Song - 2009 Remaster":                         "Song",
		"Song | Official Video | 4K":                   "Song",
		"Song 【MV】":                                    "Song",
		"Song (Part 2)":                                "Song (Part 2)", // part of the name
		"Defeated Heart":                               "Defeated Heart",
		"Don't Stop Me Now (Live at Wembley '86) [HQ]": "Don't Stop Me Now",
	} {
		if got := CleanTitle(in); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanArtist(t *testing.T) {
	for in, want := range map[string]string{
		"Queen Official ✓": "Queen",
		"Adele - Topic":    "Adele",
		"TaylorSwiftVEVO":  "TaylorSwift",
		"Radiohead ✓":      "Radiohead",
		"Muse":             "Muse",
	} {
		if got := CleanArtist(in); got != want {
			t.Errorf("CleanArtist(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrimaryArtist(t *testing.T) {
	for in, want := range map[string]string{
		"Simon & Garfunkel":     "Simon",
		"Drake, Rihanna":        "Drake",
		"Calvin Harris feat. X": "Calvin Harris",
		"Daft Punk":             "Daft Punk",
	} {
		if got := PrimaryArtist(in); got != want {
			t.Errorf("PrimaryArtist(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromVideo(t *testing.T) {
	for _, tc := range []struct {
		title, channel string
		want           Query
	}{
		{"Queen – Bohemian Rhapsody (Official Video Remastered)", "Queen Official ✓",
			Query{Artist: "Queen", Title: "Bohemian Rhapsody", Duration: 360}},
		{"Daft Punk - Get Lucky ft. Pharrell Williams [Lyrics]", "Lyric Channel",
			Query{Artist: "Daft Punk", Title: "Get Lucky", Duration: 360}},
		{"Hello (Official Music Video)", "AdeleVEVO",
			Query{Artist: "Adele", Title: "Hello", Duration: 360}},
		{`Artist - "Quoted Song" | Live Session`, "Some Channel",
			Query{Artist: "Artist", Title: "Quoted Song", Duration: 360}},
		{"[MV] IU - Blueming", "1theK ✓",
			Query{Artist: "IU", Title: "Blueming", Duration: 360}},
	} {
		if got := FromVideo(tc.title, tc.channel, 360); got != tc.want {
			t.Errorf("FromVideo(%q, %q) = %+v, want %+v", tc.title, tc.channel, got, tc.want)
		}
	}
}

func TestQueryKey(t *testing.T) {
	a := Query{Artist: "Queen", Title: "Song", Album: "A", Duration: 200.4}
	b := Query{Artist: "queen", Title: "SONG", Album: "a", Duration: 199.6}
	if a.Key() != b.Key() {
		t.Error("the same song has two keys")
	}
	if a.Key() == (Query{Artist: "Queen", Title: "Other", Album: "A", Duration: 200}).Key() {
		t.Error("two songs have the same key")
	}
}
