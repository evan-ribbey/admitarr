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
