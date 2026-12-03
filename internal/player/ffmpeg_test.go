package player

import (
	"os"
	"testing"
)

// A WMA the player cannot decode itself plays through the host's ffmpeg:
// the song is converted to a WAV and opened as one, with its length.
func TestFFmpegDecodesWMA(t *testing.T) {
	if !ffmpegAvailable() {
		t.Skip("the host has no ffmpeg")
	}
	b, err := os.ReadFile("testdata/tone.wma")
	if err != nil {
		t.Fatal(err)
	}
	dl := opened(nil, int64(len(b)))
	// opened() takes a file; hand it the bytes in memory instead.
	dl.file = nil
	dl.data = b
	dl.n = int64(len(b))

	s, err := openStream(dl, 500)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.SampleRate() != 44100 {
		t.Fatalf("sample rate %d, want 44100", s.SampleRate())
	}
	if s.Len() < 20000 || s.Len() > 24000 {
		t.Fatalf("frames %d, want about 22050 of half a second", s.Len())
	}
	buf := make([]float32, 4096)
	n, _ := s.Read(buf)
	if n == 0 {
		t.Fatal("the ffmpeg stream decoded no samples")
	}
}
