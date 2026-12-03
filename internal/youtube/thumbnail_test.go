package youtube

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A 16:9 image, red in the middle and blue on the sides.
func wideImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{0, 0, 255, 255}
			if x >= (w-h)/2 && x < (w+h)/2 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestSquareCrop(t *testing.T) {
	sq := squareCrop(wideImage(320, 180))
	if b := sq.Bounds(); b.Dx() != 180 || b.Dy() != 180 {
		t.Fatalf("crop is %v, want 180x180", b)
	}
	for _, p := range []image.Point{{0, 0}, {179, 179}, {90, 90}} {
		if r, _, b, _ := sq.At(p.X, p.Y).RGBA(); r>>8 != 255 || b != 0 {
			t.Errorf("pixel %v is not from the middle of the image", p)
		}
	}
}

// The large thumbnail is missing: the small one is used, cropped.
func TestSaveThumbnailFallsBack(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	var small bytes.Buffer
	if err := jpeg.Encode(&small, wideImage(320, 180), nil); err != nil {
		t.Fatal(err)
	}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/mqdefault.jpg") {
			_, _ = w.Write(small.Bytes())
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := thumbBase
	thumbBase = srv.URL + "/vi/"
	defer func() { thumbBase = old }()

	path, err := SaveThumbnail(context.Background(), "dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	defer RemoveThumbnail(path)
	if want := []string{"/vi/dQw4w9WgXcQ/hq720.jpg", "/vi/dQw4w9WgXcQ/mqdefault.jpg"}; strings.Join(asked, " ") != strings.Join(want, " ") {
		t.Errorf("asked for %v, want %v", asked, want)
	}
	if !strings.HasPrefix(filepath.Base(path), thumbPrefix) || filepath.Dir(path) != filepath.Clean(os.TempDir()) {
		t.Errorf("saved to %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := jpeg.DecodeConfig(f)
	if err != nil || cfg.Width != 180 || cfg.Height != 180 {
		t.Errorf("saved %dx%d (err %v), want 180x180", cfg.Width, cfg.Height, err)
	}

	RemoveThumbnail(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("RemoveThumbnail left the file")
	}
}

func TestSaveThumbnailRejectsBadIDs(t *testing.T) {
	if _, err := SaveThumbnail(context.Background(), "../../etc"); err == nil {
		t.Error("a bad id was accepted")
	}
}
