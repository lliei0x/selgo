package app

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/audio"

	"selgo/internal/translate"
)

func TestAudioOutputWaitReportsCompletionAndCancellation(t *testing.T) {
	if err := waitAudioOutput(context.Background(), func() bool { return false }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := waitAudioOutput(ctx, func() bool { cancel(); return true }); !errors.Is(err, context.Canceled) {
		t.Fatal("output wait ignored cancellation", err)
	}
	if err := waitAudioOutput(ctx, func() bool { t.Fatal("cancelled output was polled"); return true }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestAudioOutputCompletionPreservesReadingAndRejectsStalePlayer(t *testing.T) {
	page := previewPage()
	page.Scroll.Y, page.Original = 83, true
	q := &queryWindow{app: testApp(), session: translate.NewSession(nil), page: page}
	defer q.dispose()
	current := audio.NewSound(48000, 1, []float32{0}).NewPlayer()
	old := audio.NewSound(48000, 1, []float32{0}).NewPlayer()
	defer old.Close()
	ctx, cancel := context.WithCancel(context.Background())
	q.audioCancel, q.player, q.audioVersion = cancel, current, 3
	q.audioVoice, q.audioURL = "英式", "current"
	q.completeAudioOutput(ctx, 3, old)
	q.completeAudioOutput(ctx, 2, current)
	if q.audioError != "" || q.player != current || ctx.Err() != nil {
		t.Fatal("stale output changed the current task")
	}
	q.completeAudioOutput(ctx, 3, current)
	if q.audioError != "" || q.player != nil || q.audioCancel != nil || ctx.Err() == nil || q.page != page || page.Scroll.Y != 83 || !page.Original || q.errorText != "" {
		t.Fatal("output completion changed reading state or retained the player")
	}
	q.stopAudio()
	q.completeAudioOutput(context.Background(), 3, current)
	if q.audioError != "" {
		t.Fatal("old output completion changed state after cancellation")
	}
	q.dispose()
	q.completeAudioOutput(context.Background(), q.audioVersion, current)
	if q.audioError != "" || q.page != nil {
		t.Fatal("closed query accepted an output result")
	}
}

func TestSuccessfulAudioOutputReleasesPlayerWithoutFailure(t *testing.T) {
	q := &queryWindow{app: testApp()}
	player := audio.NewSound(48000, 1, []float32{0}).NewPlayer()
	ctx, cancel := context.WithCancel(context.Background())
	q.audioCancel, q.player = cancel, player
	q.completeAudioOutput(ctx, 0, player)
	if q.player != nil || q.audioCancel != nil || ctx.Err() == nil || q.audioError != "" {
		t.Fatal("finished output retained resources or showed an error")
	}
}
