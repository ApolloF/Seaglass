package meta

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStoreImageAndHandler(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	img.Set(3, 3, color.White)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	name, err := StoreImage(dir, b.Bytes(), Icon)
	if err != nil || !reArtName.MatchString(name) || !strings.HasSuffix(name, ".png") {
		t.Fatalf("name %q err %v", name, err)
	}
	if _, err := StoreImage(dir, []byte("<svg/>"), Icon); err == nil {
		t.Error("not an image: stored")
	}
	h := ImageHandler("/ach/", dir)(http.NotFoundHandler())
	for path, want := range map[string]int{"/ach/" + name: 200, "/ach/../x.png": 404, "/ach/zz.png": 404, "/index.html": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/ach/"+name, nil))
	stored, _, err := image.DecodeConfig(rec.Body)
	if err != nil || stored.Width != maxWidth[Icon] {
		t.Errorf("served %+v %v (want scaled to %d)", stored, err, maxWidth[Icon])
	}
}

func TestStoreArtFromFile(t *testing.T) {
	dir := t.TempDir()
	encode := func(w, h int) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	art, err := StoreArt(dir, encode(900, 1350), Cover)
	if err != nil || !strings.HasPrefix(art, artPrefix) || !strings.HasSuffix(art, ".jpg") || !IsStoredArt(dir, art) {
		t.Fatalf("cover: %q %v", art, err)
	}
	// WebP is stored as JPEG or PNG, like everything served from /art/.
	webp, _ := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if art, err := StoreArt(dir, webp, Cover); err != nil || !strings.HasSuffix(art, ".jpg") {
		t.Errorf("webp cover: %q %v", art, err)
	}
	var gif bytes.Buffer
	if err := gifEncode(&gif); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		data []byte
		kind Kind
	}{
		"gif":             {gif.Bytes(), Cover},
		"not a picture":   {[]byte("<svg/>"), Cover},
		"small backdrop":  {encode(640, 360), Backdrop},
		"square logo":     {encode(300, 300), Logo},
		"larger than 20M": {append(encode(10, 10), make([]byte, MaxArtFile)...), Cover},
	} {
		if art, err := StoreArt(dir, tc.data, tc.kind); err == nil {
			t.Errorf("%s: stored as %s", name, art)
		}
	}
}

func gifEncode(w io.Writer) error {
	return gif.Encode(w, image.NewPaletted(image.Rect(0, 0, 600, 900), color.Palette{color.Black}), nil)
}
