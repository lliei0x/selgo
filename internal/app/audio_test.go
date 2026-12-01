package app

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"selgo/internal/translate"

	"github.com/egoist/mygo/audio"
)

func TestLivePronunciationPlayback(t *testing.T) {
	if os.Getenv("SELGO_AUDIO_TESTS") != "1" {
		t.Skip("requires a working audio device and public pronunciation service")
	}
	s := translate.NewService()
	defer s.Close()
	data, err := s.Audio(context.Background(), "https://dict.youdao.com/dictvoice?audio=serendipity&type=1")
	if err != nil {
		t.Fatal(err)
	}
	p, err := audio.OpenStream(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Duration() <= 0 {
		t.Fatal("audio did not decode")
	}
	p.Play()
	time.Sleep(150 * time.Millisecond)
	if p.Position() <= 0 {
		t.Fatal("playback timing did not advance")
	}
	if err := audio.Err(); err != nil {
		t.Fatal("audio output reported a device error", err)
	}
	q := &queryWindow{player: p}
	q.stopAudio()
	if q.player != nil || p.Playing() {
		t.Fatal("closing playback did not stop player")
	}
	t.Log("public pronunciation decoded, playback advanced, output reported no device error, and stopped; listening not verified")
}
