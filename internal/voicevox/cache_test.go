package voicevox

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/raa0121/goda-voicevox.vim/internal/audio"
)

func TestWAVCache(t *testing.T) {
	c := newWAVCache()
	c.setLimit(10)
	a, b, d := cacheKey{1, "a", ""}, cacheKey{1, "b", ""}, cacheKey{2, "a", ""}
	c.put(a, []byte("1234"))
	c.put(b, []byte("5678"))
	c.get(a)
	c.put(d, []byte("90ab"))
	if _, ok := c.get(b); ok {
		t.Error("b, used least recently, is kept")
	}
	if w, ok := c.get(a); !ok || string(w) != "1234" {
		t.Errorf("a = %q %v", w, ok)
	}
	if _, ok := c.get(d); !ok {
		t.Error("d is not kept")
	}
	c.put(cacheKey{3, "big", ""}, make([]byte, 11))
	if _, ok := c.get(cacheKey{3, "big", ""}); ok {
		t.Error("a WAV larger than the cache is kept")
	}
	c.setLimit(4)
	if c.size > 4 || len(c.items) != 1 {
		t.Errorf("size %d, %d items after the limit shrinks", c.size, len(c.items))
	}
	c.setLimit(0)
	if len(c.items) != 0 {
		t.Error("items kept with no cache")
	}
}

func TestSpeakUsesTheCache(t *testing.T) {
	for _, size := range []int{1, 0} {
		dir := downloaderDir(t)
		p, e := newPlugin(t, func(_ context.Context, _ audio.Format, pcm io.Reader) error {
			_, err := io.ReadAll(pcm)
			return err
		})
		h := &fakeHost{reading: make(chan string, 20)}
		c := cfg(dir)
		c["cache_size"] = int64(size)
		for i := 1; i <= 2; i++ {
			if _, err := p.Handlers()["speak"](context.Background(), h, []any{c, speech(3, i, "同じ")}); err != nil {
				t.Fatal(err)
			}
			for got := ""; got != fmt.Sprintf("%d:-1", i); got = <-h.reading {
			}
		}
		e.mu.Lock()
		want := map[int]int{1: 1, 0: 2}[size]
		if len(e.texts) != want {
			t.Errorf("cache of %d MiB: made %d times, want %d", size, len(e.texts), want)
		}
		e.mu.Unlock()
	}
}
