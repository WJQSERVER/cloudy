//go:build linux && (amd64 || arm64)

package player

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// The host's ffmpeg decodes what the player's own decoders do not read:
// WMA, APE and the rest of the containers a cloud drive fills with. Its
// sound is converted to a WAV in a temporary file, which the player opens
// as any WAV: seeking, the length and the loudness of it all work. The
// binary is the listener's own; nothing is bundled, and where it is
// missing, such songs are skipped as unsupported, as without.

var (
	ffmpegOnce  sync.Once
	ffmpegPath  string
	ffmpegFound bool
)

// ffmpegAvailable reports whether the host has an ffmpeg binary. Probed
// once: the listener installs one, the app does not.
func ffmpegAvailable() bool {
	ffmpegOnce.Do(func() {
		path, err := exec.LookPath("ffmpeg")
		if err != nil {
			return
		}
		// A probe of the version, for an ffmpeg that is there but does
		// not run (a broken install, an incompatible libc).
		if err := exec.Command(path, "-version").Run(); err != nil {
			return
		}
		ffmpegPath, ffmpegFound = path, true
	})
	return ffmpegFound
}

// openFFmpegStream has the host's ffmpeg convert dl's song to a WAV in a
// temporary file, and opens that as the player opens any WAV: seeking,
// the length and the loudness of it all work. Both temporary files go
// when the stream does. It waits for the whole song to download first, as
// ffmpeg reads the file as it is; the songs it decodes are small next to
// what a FLAC of the same length takes, so the wait is short.
func openFFmpegStream(dl *download, format string) (stream, error) {
	if !ffmpegAvailable() {
		return nil, &UnsupportedError{Format: format}
	}
	// The whole song, as ffmpeg reads a file it can seek in. A song whose
	// size the server did not say waits until the download ends either way
	// (waitFor holds past an unknown size to done).
	size := dl.waitFor(dl.totalSize())
	if size <= 0 {
		return nil, &UnsupportedError{Format: format}
	}

	in, err := os.CreateTemp("", "cloudy-ffmpeg-*.audio")
	if err != nil {
		return nil, &UnsupportedError{Format: format}
	}
	out, err := os.CreateTemp("", "cloudy-ffmpeg-*.wav")
	if err != nil {
		os.Remove(in.Name())
		in.Close()
		return nil, &UnsupportedError{Format: format}
	}
	out.Close()
	cleanup := func() {
		os.Remove(in.Name())
		os.Remove(out.Name())
	}

	buf := make([]byte, 1<<20)
	for written := int64(0); written < size; {
		n := min(int64(len(buf)), size-written)
		if _, err := dl.readAt(buf[:n], written); err != nil {
			cleanup()
			return nil, fmt.Errorf("ffmpeg: the song could not be read: %w", err)
		}
		if _, err := in.Write(buf[:n]); err != nil {
			cleanup()
			return nil, fmt.Errorf("ffmpeg: the song could not be written: %w", err)
		}
		written += n
	}
	in.Close()

	cmd := exec.Command(ffmpegPath, "-v", "error", "-y", "-i", in.Name(),
		"-f", "wav", "-c:a", "pcm_f32le", out.Name())
	if errout, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		detail := strings.TrimSpace(string(errout))
		if detail != "" {
			words := strings.Fields(detail)
			if len(words) > 8 {
				words = words[:8]
			}
			detail = "：" + strings.Join(words, " ")
		}
		return nil, fmt.Errorf("ffmpeg: 转换失败%s", detail)
	}

	wav, err := os.Open(out.Name())
	if err != nil {
		cleanup()
		return nil, &UnsupportedError{Format: format}
	}
	info, err := wav.Stat()
	if err != nil {
		wav.Close()
		cleanup()
		return nil, &UnsupportedError{Format: format}
	}
	s, err := openWAVStream(opened(wav, info.Size()))
	if err != nil {
		wav.Close()
		cleanup()
		return nil, &UnsupportedError{Format: format}
	}
	// The WAV's own drop closes the download of it, which is nothing; the
	// temporary files go with the stream instead.
	s.drop = cleanup
	return s, nil
}
