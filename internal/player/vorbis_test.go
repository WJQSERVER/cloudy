package player

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
)

// An Ogg Vorbis stream is decoded by MyGo's decoder on every platform, not
// just where Media Foundation can take AAC.
func TestOpenOGGStream(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.ogg")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	dl := startDownload(srv.URL, int64(len(data)), nil, nil, nil)
	s, err := openStream(dl, 500)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.SampleRate() != 22050 {
		t.Fatalf("sample rate %d, want 22050", s.SampleRate())
	}
	buf := make([]float32, 4096)
	n, _ := s.Read(buf)
	if n == 0 {
		t.Fatal("the Ogg decoded no samples")
	}
}
