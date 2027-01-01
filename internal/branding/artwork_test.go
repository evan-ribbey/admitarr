package branding

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestArtworkFormats(t *testing.T) {
	// Tiny solid-color fixtures. No runtime decoders are needed for modern formats.
	for mime, encoded := range map[string]string{
		"image/png":    "iVBORw0KGgoAAAANSUhEUgAAABAAAAAQCAIAAACQkWg2AAAAGElEQVR4nGNkaGAgCTCRpnxUw6iGoaQBALsfAKDg6Y6zAAAAAElFTkSuQmCC",
		"image/gif":    "R0lGODdhEAAQAIEAAACAAAAAAAAAAAAAACwAAAAAEAAQAEAIHQABCBxIsKDBgwgTKlzIsKHDhxAjSpxIsaLFgQEBADs=",
		"image/webp":   "UklGRjoAAABXRUJQVlA4IC4AAADQAQCdASoQABAAAUAmJaACdLoB+AADsAD+82mX/mwIGaH0wf+mkeNI8aR8poAA",
		"image/x-icon": "AAABAAEAEBAAAAAAIABRAAAAFgAAAIlQTkcNChoKAAAADUlIRFIAAAAQAAAAEAgCAAAAkJFoNgAAABhJREFUeJxjZGhgIAkwkaZ8VMOohqGkAQC7HwCg4OmOswAAAABJRU5ErkJggg==",
		"image/avif":   "AAAAIGZ0eXBhdmlmAAAAAGF2aWZtaWYxbWlhZk1BMUIAAADrbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAcGljdAAAAAAAAAAAAAAAAAAAAAAOcGl0bQAAAAAAAQAAAB5pbG9jAAAAAEQAAAEAAQAAAAEAAAETAAAAKgAAAChpaW5mAAAAAAABAAAAGmluZmUCAAAAAAEAAGF2MDFDb2xvcgAAAABqaXBycAAAAEtpcGNvAAAAFGlzcGUAAAAAAAAAEAAAABAAAAAQcGl4aQAAAAADCAgIAAAADGF2MUOBAAwAAAAAE2NvbHJuY2x4AAEADQAGgAAAABdpcG1hAAAAAAAAAAEAAQQBAoMEAAAAMm1kYXQSAAoJGAz/2iAhoNCAMhsUx4eGZQIIIJ5QAAAAOtxBfmJJwdgEWgPNZRE=",
	} {
		t.Run(mime, func(t *testing.T) {
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			b, err := artwork(data)
			if err != nil || ImageType(b) != mime {
				t.Fatalf("got %q: %v", ImageType(b), err)
			}
		})
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 3840, 12)), nil); err != nil {
		t.Fatal(err)
	}
	b := append([]byte("\xff\xd8\xff\xe1\x00\x09private"), jpg.Bytes()[2:]...)
	cleaned, err := artwork(append(b, []byte("trailing")...))
	if err != nil || !bytes.Equal(cleaned, jpg.Bytes()) {
		t.Fatal("JPEG metadata or compressed data changed incorrectly")
	}
	for _, bad := range [][]byte{nil, []byte("<html>not artwork</html>"), []byte(`<svg xmlns="http://www.w3.org/2000/svg">`), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/><html/>`), jpg.Bytes()[:jpg.Len()-2], []byte("RIFF0000WEBPVP8L")} {
		if _, err := artwork(bad); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}

func TestPocketArtworkLimit(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="3840" height="2160">`
	const tail = "</svg>"
	b := append([]byte(head), bytes.Repeat([]byte(" "), MaxImage-len(head)-len(tail))...)
	b = append(b, tail...)
	if len(b) != 10<<20 {
		t.Fatal("Pocket ID limit changed")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b)
		if r.URL.Path == "/api/application-assets/large" {
			w.Write([]byte(" "))
		}
	}))
	defer srv.Close()
	p := pocketSource{srv.URL, srv.Client()}
	got, ok := p.artwork(t.Context(), nil, "background")
	if !ok || !bytes.Equal(got, b) {
		t.Fatal("did not import exact limit")
	}
	got, ok = p.artwork(t.Context(), got, "large")
	if ok || !bytes.Equal(got, b) {
		t.Fatal("oversized response replaced artwork")
	}
	if _, err := artwork(append(b, ' ')); err == nil {
		t.Fatal("accepted oversized upload")
	}
	// JSON carries base64 and padding for each of the three images.
	size := 3 * base64.StdEncoding.EncodedLen(MaxImage)
	envelope, _ := json.Marshal(Settings{Revision: string(bytes.Repeat([]byte("a"), 64))})
	if size+len(envelope) > MaxRequest {
		t.Fatal("request limit too small")
	}
}

func TestJPEGOrientation(t *testing.T) {
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 64, 32)), nil); err != nil {
		t.Fatal(err)
	}
	withAPP1 := func(payload string) []byte {
		b := []byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(payload) + 2)}
		b = append(b, payload...)
		return append(b, jpg.Bytes()[2:]...)
	}
	// Little-endian TIFF with a non-default offset, a preceding tag, and
	// sensitive text. Only the orientation should survive the first pass.
	const prefix = "Exif\x00\x00II*\x00\x0a\x00\x00\x00xx\x02\x00" +
		"\x0e\x01\x02\x00\x08\x00\x00\x00\x28\x00\x00\x00" +
		"\x12\x01\x03\x00\x01\x00\x00\x00"
	const suffix = "\x00\x00\x00\x00private\x00"
	for n := byte(2); n <= 8; n++ {
		b := withAPP1(prefix + string([]byte{n, 0, 0, 0}) + suffix)
		got, err := artwork(b)
		if err != nil || len(got) != jpg.Len()+36 || !bytes.Equal(got[38:], jpg.Bytes()[2:]) || bytes.Contains(got, []byte("private")) || got[31] != n {
			t.Fatalf("orientation %d: did not retain just the orientation and original image", n)
		}
		// The canonical output is big endian. Reading it from disk again must
		// not alter the tag, grow the image, or recompress the frame.
		reloaded, err := artwork(got)
		if err != nil || !bytes.Equal(reloaded, got) {
			t.Fatalf("orientation %d changed on reload", n)
		}
	}
	for _, payload := range []string{
		"Exif\x00\x00II*\x00\xff\xff\xff\xff",
		"Exif\x00\x00MM\x00*\x00\x00\x00\x08\xff\xff",
		prefix + "\x06\x00\x00\x00",
		prefix + "\x01\x00\x00\x00" + suffix,
		prefix + "\x00\x00\x00\x00" + suffix,
		prefix + "\x09\x00\x00\x00" + suffix,
	} {
		got, err := artwork(withAPP1(payload))
		if err != nil || !bytes.Equal(got, jpg.Bytes()) {
			t.Fatal("unneeded or malformed metadata was not removed")
		}
	}
}
