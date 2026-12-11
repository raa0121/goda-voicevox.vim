package voicevox

import (
	"bytes"
	"container/list"
	"errors"
	"io"
	"sync"
)

type cacheKey struct {
	style  uint32
	text   string
	params string
}

type cacheEntry struct {
	key cacheKey
	wav []byte
}

// wavCache keeps the WAV of the texts read last, up to limit bytes: the
// one used least recently goes first.
type wavCache struct {
	mu    sync.Mutex
	limit int
	size  int
	order *list.List // of *cacheEntry, the most recent first
	items map[cacheKey]*list.Element
}

func newWAVCache() *wavCache {
	return &wavCache{order: list.New(), items: map[cacheKey]*list.Element{}}
}

func (c *wavCache) setLimit(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit = n
	c.evict()
}

func (c *wavCache) get(k cacheKey) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[k]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*cacheEntry).wav, true
}

func (c *wavCache) put(k cacheKey, wav []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(wav) > c.limit {
		return
	}
	if el, ok := c.items[k]; ok {
		c.size -= len(el.Value.(*cacheEntry).wav)
		c.order.Remove(el)
	}
	c.items[k] = c.order.PushFront(&cacheEntry{key: k, wav: wav})
	c.size += len(wav)
	c.evict()
}

// evict is called with c.mu held.
func (c *wavCache) evict() {
	for c.size > c.limit {
		el := c.order.Back()
		e := el.Value.(*cacheEntry)
		c.order.Remove(el)
		delete(c.items, e.key)
		c.size -= len(e.wav)
	}
}

func (c *wavCache) fits(n int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return n <= c.limit
}

// cachedSynthesizer reads from the cache what was made before, and keeps
// what it makes.
type cachedSynthesizer struct {
	synthesizer
	cache *wavCache
}

func (s cachedSynthesizer) synthesize(text string, st Style, p Params, stream bool) (io.ReadCloser, error) {
	k := cacheKey{style: st.ID, text: text, params: p.key()}
	if wav, ok := s.cache.get(k); ok {
		return io.NopCloser(bytes.NewReader(wav)), nil
	}
	rc, err := s.synthesizer.synthesize(text, st, p, stream)
	if err != nil {
		return nil, err
	}
	return &recorder{rc: rc, cache: s.cache, key: k}, nil
}

// recorder keeps a WAV once it has been read whole: a speech stopped in the
// middle of a line leaves nothing in the cache.
type recorder struct {
	rc    io.ReadCloser
	cache *wavCache
	key   cacheKey
	buf   bytes.Buffer
	// done is true once nothing more is to be kept: the WAV is larger than
	// the cache, or it is kept already.
	done bool
}

func (r *recorder) Read(p []byte) (int, error) {
	n, err := r.rc.Read(p)
	if !r.done {
		r.buf.Write(p[:n])
		r.done = !r.cache.fits(r.buf.Len())
		if r.done {
			r.buf = bytes.Buffer{}
		}
	}
	if errors.Is(err, io.EOF) && !r.done {
		r.cache.put(r.key, r.buf.Bytes())
		r.buf = bytes.Buffer{}
		r.done = true
	}
	return n, err
}

func (r *recorder) Close() error { return r.rc.Close() }
