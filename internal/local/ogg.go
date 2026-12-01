package local

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/jfreymuth/oggvorbis"
)

// readOGG reads an Ogg Vorbis file's length and tags. Vorbis comments are
// the ID3 of the format: TITLE, ARTIST and ALBUM, case-insensitive, each
// "KEY=value". What they leave out is filled in from the file's name.
func readOGG(f *os.File, _ int64, s *Song) {
	r, err := oggvorbis.NewReader(io.ReadSeeker(f))
	if err != nil {
		return
	}
	if rate := r.SampleRate(); rate > 0 && r.Length() > 0 {
		s.Duration = time.Duration(float64(r.Length()) / float64(rate) * float64(time.Second))
	}
	for _, c := range r.CommentHeader().Comments {
		key, value, ok := strings.Cut(c, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(key)) {
		case "TITLE":
			s.Title = value
		case "ARTIST":
			s.Artist = value
		case "ALBUM":
			s.Album = value
		}
	}
}
