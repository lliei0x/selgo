package translate

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveProviders(t *testing.T) {
	if os.Getenv("SELGO_LIVE_TESTS") != "1" {
		t.Skip("public provider probes are opt-in")
	}
	s := NewService()
	defer s.Close()
	for _, sample := range []struct {
		name string
		mode Mode
		text string
	}{
		{"dictionary", Selection, "serendipity"}, {"input", Input, "你好，世界"}, {"english", Input, "Hello, world!"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			start := time.Now()
			r, err := s.Translate(context.Background(), sample.mode, sample.text)
			if err != nil {
				t.Fatal(err)
			}
			if r.CopyText() == "" {
				t.Fatal("empty successful result")
			}
			if sample.name == "dictionary" && r.Kind != DictionaryKind {
				t.Fatal("dictionary unavailable; service fell back")
			}
			t.Logf("kind=%s elapsed=%s detection=%v", r.Kind, time.Since(start).Round(time.Millisecond), r.Detected != nil)
		})
	}
}
