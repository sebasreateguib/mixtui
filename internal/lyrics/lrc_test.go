package lyrics

import (
	"reflect"
	"testing"
	"time"
)

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

func TestParseLRC(t *testing.T) {
	in := "[ar:Someone]\r\n[ti:Song]\n" +
		"[00:17.12] I feel your breath\n" +
		"[00:20.4]A soft caress\n" +
		"[01:02.345]  Three   digits \n" +
		"[00:49.72]\n" +
		"[00:05][02:00.00]Chorus\n" +
		"[00:30:50]Colon fraction\n" +
		"[00:40.00]<00:40.00>Word <00:41.50>sync\n" +
		"no time here\n"
	want := []Line{
		{ms(5000), "Chorus"},
		{ms(17120), "I feel your breath"},
		{ms(20400), "A soft caress"},
		{ms(30500), "Colon fraction"},
		{ms(40000), "Word sync"},
		{ms(49720), ""},
		{ms(62345), "Three digits"},
		{ms(120000), "Chorus"},
	}
	if got := ParseLRC(in); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLRC:\n got %v\nwant %v", got, want)
	}
}

func TestParseLRCOffset(t *testing.T) {
	// A positive offset shows the lines earlier.
	got := ParseLRC("[offset:+500]\n[00:00.20]First\n[00:10.00]Second")
	want := []Line{{0, "First"}, {ms(9500), "Second"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseLRCEmpty(t *testing.T) {
	if got := ParseLRC("just plain\nlyrics"); len(got) != 0 {
		t.Errorf("plain text gave %v", got)
	}
}

func TestCurrentLine(t *testing.T) {
	lines := []Line{{ms(1000), "a"}, {ms(5000), "b"}, {ms(5000), "b2"}, {ms(9000), "c"}}
	for _, tc := range []struct {
		pos  time.Duration
		want int
	}{
		{0, -1},
		{ms(999), -1},
		{ms(1000), 0},
		{ms(4999), 0},
		{ms(5000), 2}, // the last of the lines that start together
		{ms(8000), 2},
		{ms(9000), 3},
		{time.Hour, 3},
	} {
		if got := CurrentLine(lines, tc.pos); got != tc.want {
			t.Errorf("CurrentLine(%v) = %d, want %d", tc.pos, got, tc.want)
		}
	}
	if got := CurrentLine(nil, time.Minute); got != -1 {
		t.Errorf("no lines: %d", got)
	}
}

func TestFromText(t *testing.T) {
	l := FromText("[00:01.00]One\n[00:02.00]Two", "", "x")
	if len(l.Synced) != 2 || !reflect.DeepEqual(l.Plain, []string{"One", "Two"}) {
		t.Errorf("synced only: %+v", l)
	}
	l = FromText("", "\n\nOne\r\n\r\nTwo\n\n", "x")
	if l.Synced != nil || !reflect.DeepEqual(l.Plain, []string{"One", "", "Two"}) {
		t.Errorf("plain only: %+v", l)
	}
	if l := FromText("", "  \n", "x"); l.Found() {
		t.Errorf("blank lyrics are found: %+v", l)
	}
}
