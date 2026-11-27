package audio

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// Player plays PCM streams one at a time.
//
// oto allows a single context per process, and its format is fixed when it
// is made: the first stream decides it, and a stream of another format is
// refused.
type Player struct {
	mu     sync.Mutex
	ctx    *oto.Context
	format Format
}

func (p *Player) context(f Format) (*oto.Context, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx != nil {
		if f != p.format {
			return nil, fmt.Errorf("audio: %+v differs from the format of the first sound, %+v", f, p.format)
		}
		return p.ctx, nil
	}
	if f.BitsPerSample != 16 {
		return nil, fmt.Errorf("audio: %d bits per sample is not supported", f.BitsPerSample)
	}
	c, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   f.SampleRate,
		ChannelCount: f.ChannelCount,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, fmt.Errorf("audio: %w", err)
	}
	<-ready
	p.ctx, p.format = c, f
	return c, nil
}

// Play plays the PCM of format f read from pcm, and returns when it has
// been played or ctx is done.
func (p *Player) Play(ctx context.Context, f Format, pcm io.Reader) error {
	c, err := p.context(f)
	if err != nil {
		return err
	}
	pl := c.NewPlayer(pcm)
	defer pl.Close()
	pl.Play()
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for pl.IsPlaying() {
		select {
		case <-ctx.Done():
			pl.Pause()
			return ctx.Err()
		case <-t.C:
		}
	}
	return pl.Err()
}
