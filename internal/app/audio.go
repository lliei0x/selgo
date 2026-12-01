package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/audio"
)

func waitAudioOutput(ctx context.Context, playing func() bool) error {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !playing() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (q *queryWindow) completeAudioOutput(ctx context.Context, version uint64, player *audio.Player) {

	if q.closed || ctx.Err() != nil || version != q.audioVersion || q.player != player {
		return
	}
	if q.audioCancel != nil {
		q.audioCancel()
		q.audioCancel = nil
	}
	player.Close()
	q.player = nil
	q.invalidate()
}
