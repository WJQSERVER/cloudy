package local

import (
	"testing"
	"time"
)

// An Ogg Vorbis file's length is read from its decoder, and its name fills
// in what its comments leave out.
func TestReadOGG(t *testing.T) {
	s, err := Read("testdata/tone.ogg")
	if err != nil {
		t.Fatal(err)
	}
	if s.Duration < 400*time.Millisecond || s.Duration > 600*time.Millisecond {
		t.Fatalf("duration %v, want about half a second", s.Duration)
	}
	if s.Title != "tone" {
		t.Fatalf("title %q, want the file's name", s.Title)
	}
}
