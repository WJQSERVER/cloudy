package player

import (
	"errors"
	"io"
	"sync"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/vorbis" // register Ogg Vorbis with package audio
)

// seekableDownload makes a download an io.ReadSeeker for MyGo's audio
// decoders, which read a file's head and seek back from it. A plain
// downloadReader is deliberately not one: go-mp3 must not read a whole
// download before it plays. Vorbis needs seeking, and waits here for the
// bytes it asks for as it does everywhere else in the player.
type seekableDownload struct {
	downloadReader
}

func (r *seekableDownload) Seek(offset int64, whence int) (int64, error) {
	var pos int64
	switch whence {
	case io.SeekStart:
		pos = offset
	case io.SeekCurrent:
		pos = r.pos + offset
	case io.SeekEnd:
		pos = r.d.root().totalSize() + offset
	default:
		return 0, errors.New("vorbis: invalid whence")
	}
	if pos < 0 {
		return 0, errors.New("vorbis: negative position")
	}
	r.pos = pos
	return pos, nil
}

// vorbisStream decodes an Ogg Vorbis file through MyGo's decoder, for cloud
// songs uploaded as .ogg and for local Ogg files. Vorbis is a free format:
// it plays on every platform, unlike the AAC and WMA Media Foundation takes.
type vorbisStream struct {
	dl   *download
	dec  audio.Decoder
	spec *spectrum
	once sync.Once
}

func openVorbisStream(dl *download) (*vorbisStream, error) {
	r := &seekableDownload{downloadReader{d: dl, pos: id3Size(dl)}}
	dec, _, err := audio.NewDecoder(r)
	if err != nil {
		return nil, err
	}
	frames := dec.Len()
	if frames < 0 {
		frames = 0
	}
	s := &vorbisStream{dl: dl, dec: dec}
	s.spec = dl.spectrum(dec.SampleRate(), frames)
	return s, nil
}

func (s *vorbisStream) SampleRate() int { return s.dec.SampleRate() }
func (s *vorbisStream) Channels() int   { return s.dec.Channels() }
func (s *vorbisStream) Len() int64      { return s.dec.Len() }

func (s *vorbisStream) Read(dst []float32) (int, error) { return s.dec.Read(dst) }
func (s *vorbisStream) SetPosition(frame int64) error   { return s.dec.SetPosition(frame) }
func (s *vorbisStream) Close() error                    { s.once.Do(s.dl.Close); return nil }
func (s *vorbisStream) source() (*download, *spectrum)  { return s.dl, s.spec }
