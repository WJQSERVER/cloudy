package download

import "testing"

// An Ogg song keeps its extension and is checked by its page mark, so a
// cloud upload can be saved as .ogg rather than mistaken for an MP3.
func TestOGGDownload(t *testing.T) {
	if got := extensionOf("https://example.test/song.OGG"); got != "ogg" {
		t.Fatalf("extension %q, want ogg", got)
	}
	if !audioHead([]byte("OggS and the rest"), "ogg") {
		t.Fatal("an Ogg page was not recognised")
	}
}
