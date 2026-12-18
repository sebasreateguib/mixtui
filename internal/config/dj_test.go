package config

import (
	"reflect"
	"testing"
)

func TestDJSets(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := LoadDJSets(); got != nil {
		t.Fatalf("sets before making any: %v", got)
	}
	want := []DJSet{{ID: "1", Name: "Noche", Request: "algo", Songs: []DJSong{{ID: "A", Name: "One", Artist: "X", Duration: 3}}}}
	if err := SaveDJSetsLater(want)(); err != nil {
		t.Fatal(err)
	}
	if got := LoadDJSets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("sets = %+v", got)
	}

	dj := DJ{Brain: "claude", Model: "haiku", Seconds: map[string]float64{"claude": 5}}
	if err := Save(Config{DJ: dj}); err != nil {
		t.Fatal(err)
	}
	if got := Load().DJ; !reflect.DeepEqual(got, dj) {
		t.Fatalf("preferences = %+v", got)
	}
}
