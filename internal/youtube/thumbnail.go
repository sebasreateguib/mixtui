package youtube

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/sebasreateguib/applemusictui/internal/tempfile"
)

// thumbPrefix starts the name of every thumbnail file (see tempfile).
const thumbPrefix = "applemusictui-thumb-"

// thumbSizes are tried in order: hq720 (1280x720) is missing for some videos,
// mqdefault (320x180) never is. Both are 16:9 with no black bars.
var thumbSizes = []string{"hq720", "mqdefault"}

// thumbBase is where the thumbnails are; tests point it to a local server.
var thumbBase = "https://i.ytimg.com/vi/"

const maxThumbBytes = 4 << 20

// SaveThumbnail downloads the thumbnail of a video, crops the square in its
// middle, as album artwork is, and saves it as a JPEG. The caller removes the
// file with RemoveThumbnail when it is done with it.
func SaveThumbnail(ctx context.Context, id string) (string, error) {
	if !videoID.MatchString(id) {
		return "", fmt.Errorf("invalid video id %q", id)
	}
	var img image.Image
	var err error
	for _, size := range thumbSizes {
		if img, err = fetchImage(ctx, thumbBase+id+"/"+size+".jpg"); err == nil {
			break
		}
	}
	if err != nil {
		return "", err
	}

	f, err := os.CreateTemp("", filepath.Base(tempfile.Name(thumbPrefix, id+"-*.jpg")))
	if err != nil {
		return "", err
	}
	err = jpeg.Encode(f, squareCrop(img), &jpeg.Options{Quality: 90})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// RemoveThumbnail deletes a file of SaveThumbnail. An empty path is ignored.
func RemoveThumbnail(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

// RemoveStaleThumbnails deletes the thumbnails left by runs that crashed.
func RemoveStaleThumbnails() { tempfile.RemoveStale(thumbPrefix) }

func fetchImage(ctx context.Context, url string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("thumbnail: " + resp.Status)
	}
	img, _, err := image.Decode(io.LimitReader(resp.Body, maxThumbBytes))
	return img, err
}

// squareCrop returns the largest square in the middle of img.
func squareCrop(img image.Image) image.Image {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(dst, dst.Bounds(), img, image.Pt(x0, y0), draw.Src)
	return dst
}
