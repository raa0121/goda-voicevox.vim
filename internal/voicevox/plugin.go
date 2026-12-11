// Package voicevox is the goda plugin "voicevox": it reads text aloud with
// VOICEVOX CORE, through nanoda.
package voicevox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/raa0121/goda-voicevox.vim/internal/audio"
)

const Name = "voicevox"

// ScriptVersion goes with s:version in autoload/goda_voicevox.vim. Bump both
// when the Vim script and the binary no longer work together.
const ScriptVersion = 4

type synthesizer interface {
	synthesize(text string, s Style, p Params, stream bool) (io.ReadCloser, error)
	close()
}

type Plugin struct {
	// OpenEngine and Play are replaced in tests.
	OpenEngine func(Paths) (synthesizer, error)
	Play       func(ctx context.Context, f audio.Format, pcm io.Reader) error

	base   context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// job is held by the job that runs, and guards the engine: VOICEVOX
	// CORE and the audio device are used by one job at a time.
	job         sync.Mutex
	engine      synthesizer
	enginePaths Paths

	cache *wavCache

	mu     sync.Mutex
	styles map[string][]Style
	// speeches stop the speeches being read or waiting in the queue.
	speeches   map[uint64]context.CancelFunc
	lastSpeech uint64
	// queue are the jobs waiting, run in turn by one goroutine: a
	// sync.Mutex does not keep the order of those that wait for it.
	queue   []func()
	working bool
}

func New() *Plugin {
	base, cancel := context.WithCancel(context.Background())
	var player audio.Player
	return &Plugin{
		OpenEngine: func(p Paths) (synthesizer, error) { return openEngine(p) },
		Play:       player.Play,
		base:       base,
		cancel:     cancel,
		styles:     map[string][]Style{},
		speeches:   map[uint64]context.CancelFunc{},
		cache:      newWAVCache(),
	}
}

func (p *Plugin) Name() string { return Name }

func (p *Plugin) ScriptVersion() int { return ScriptVersion }

func (p *Plugin) Handlers() map[string]sdk.Handler {
	return map[string]sdk.Handler{
		// speak(config, speech): reads speech.lines aloud, after stopping
		// what is being read, or after it with speech.queue. It returns
		// once the job is started; the errors of the job are told by
		// goda_voicevox#_message().
		// goda_voicevox#_reading(speech.id, index) is called as the line of
		// index starts to be heard, and with an index of -1 once the job
		// ends.
		"speak": p.speak,
		// save(config, speech, path): writes speech.lines read aloud to the
		// WAV file path, in the background as speak, with the credits of
		// the speakers in it, and with config.credit_file in a text file of
		// the same name.
		"save": p.save,
		// speakers(config) -> [{id, label}]: the talk styles of the models.
		"speakers": p.speakers,
		// stop(): stops what speak is reading, and the speeches waiting.
		// The files of save are still written.
		"stop": p.stop,
	}
}

func (p *Plugin) stop(context.Context, sdk.Host, []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopSpeeches()
	return nil, nil
}

// stopSpeeches is called with p.mu held.
func (p *Plugin) stopSpeeches() {
	for k, stop := range p.speeches {
		stop()
		delete(p.speeches, k)
	}
}

func (p *Plugin) Close(ctx context.Context) error {
	p.cancel()
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	p.job.Lock()
	defer p.job.Unlock()
	if p.engine != nil {
		p.engine.close()
		p.engine = nil
	}
	return nil
}

// Speech is what speak and save read.
type Speech struct {
	// Style is the ID of the style that reads.
	Style uint32   `json:"style"`
	Lines []string `json:"lines"`
	// ID tells the notifications of speak apart.
	ID int64 `json:"id"`
	// Mode is that of Shape.
	Mode string `json:"mode"`
	// First is the number of the first line in its buffer, or 0.
	First int `json:"first"`
	// Queue reads the speech after those being read, instead of stopping
	// them.
	Queue bool `json:"queue"`
}

func (p *Plugin) speak(_ context.Context, h sdk.Host, params []any) (any, error) {
	var c Config
	var sp Speech
	if err := sdk.DecodeArgs(params, &c, &sp); err != nil {
		return nil, err
	}
	id := sp.ID
	r, err := p.prepare(c, sp)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if !sp.Queue {
		p.stopSpeeches()
	}
	ctx, stop := context.WithCancel(p.base)
	p.lastSpeech++
	key := p.lastSpeech
	p.speeches[key] = stop
	p.mu.Unlock()

	p.start(ctx, h, r.paths, func(ctx context.Context, e synthesizer) error {
		for _, t := range r.texts {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := p.speakOne(ctx, h, e, t, id); err != nil {
				return err
			}
		}
		return nil
	}, func() {
		p.mu.Lock()
		delete(p.speeches, key)
		p.mu.Unlock()
		stop()
		p.notifyReading(h, id, -1)
	})
	return nil, nil
}

func (p *Plugin) notifyReading(h sdk.Host, id int64, index int) {
	if h != nil {
		_ = h.Notify(p.base, "goda_voicevox#_reading", id, index)
	}
}

func (p *Plugin) speakOne(ctx context.Context, h sdk.Host, e synthesizer, t Text, id int64) error {
	wav, err := e.synthesize(t.Text, t.Style, t.Params, true)
	if err != nil {
		return err
	}
	defer wav.Close()
	f, pcm, err := audio.ReadHeader(wav)
	if err != nil {
		return err
	}
	p.notifyReading(h, id, t.Index)
	return p.Play(ctx, f, pcm)
}

func (p *Plugin) save(_ context.Context, h sdk.Host, params []any) (any, error) {
	var c Config
	var sp Speech
	var path string
	if err := sdk.DecodeArgs(params, &c, &sp, &path); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("goda-voicevox: no file name")
	}
	r, err := p.prepare(c, sp)
	if err != nil {
		return nil, err
	}
	p.start(p.base, h, r.paths, func(ctx context.Context, e synthesizer) error {
		f, pcm, err := synthesizeAll(ctx, e, r.texts)
		if err != nil {
			return err
		}
		credits := Credits(r.texts)
		if err := writeWAV(path, f, pcm, credits); err != nil {
			return err
		}
		wrote := path
		if c.CreditFile {
			txt := CreditPath(path)
			if err := writeAtomic(txt, []byte(strings.Join(credits, "\n")+"\n")); err != nil {
				return err
			}
			wrote += " and " + txt
		}
		p.message(h, "info", fmt.Sprintf("wrote %s (%s)", wrote, strings.Join(credits, ", ")))
		return nil
	}, nil)
	return nil, nil
}

// synthesizeAll joins the PCM of every text, to write one WAV file.
func synthesizeAll(ctx context.Context, e synthesizer, texts []Text) (audio.Format, []byte, error) {
	var f audio.Format
	var pcm bytes.Buffer
	for i, t := range texts {
		if err := ctx.Err(); err != nil {
			return audio.Format{}, nil, err
		}
		wav, err := e.synthesize(t.Text, t.Style, t.Params, false)
		if err != nil {
			return audio.Format{}, nil, err
		}
		tf, data, err := audio.ReadHeader(wav)
		if err == nil {
			if i == 0 {
				f = tf
			} else if tf != f {
				err = fmt.Errorf("the format changed from %+v to %+v", f, tf)
			}
		}
		if err == nil {
			_, err = pcm.ReadFrom(data)
		}
		wav.Close()
		if err != nil {
			return audio.Format{}, nil, err
		}
	}
	return f, pcm.Bytes(), nil
}

// Credits are those the terms of the voice models want where what they
// read is published, one for each speaker of texts, in the order they speak.
func Credits(texts []Text) []string {
	var credits []string
	seen := map[string]bool{}
	for _, t := range texts {
		if !seen[t.Style.Speaker] {
			seen[t.Style.Speaker] = true
			credits = append(credits, "VOICEVOX:"+t.Style.Speaker)
		}
	}
	return credits
}

// CreditPath is the text file of the credits of the WAV file path: its name
// with ".txt" for its extension.
func CreditPath(path string) string {
	txt := strings.TrimSuffix(path, filepath.Ext(path)) + ".txt"
	if txt == path {
		return path + ".txt"
	}
	return txt
}

// The credits are in the artist and the comment: players show one or the
// other.
func writeWAV(path string, f audio.Format, pcm []byte, credits []string) error {
	credit := strings.Join(credits, ", ")
	var b bytes.Buffer
	if err := audio.WriteWAV(&b, f, pcm, audio.InfoItem{ID: "IART", Text: credit}, audio.InfoItem{ID: "ICMT", Text: credit}); err != nil {
		return err
	}
	return writeAtomic(path, b.Bytes())
}

// The file is replaced only once it is whole.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".goda-voicevox-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

type styleItem struct {
	ID    uint32 `json:"id"`
	Label string `json:"label"`
}

func (p *Plugin) speakers(_ context.Context, _ sdk.Host, params []any) (any, error) {
	var c Config
	if err := sdk.DecodeArgs(params, &c); err != nil {
		return nil, err
	}
	paths, err := Resolve(c)
	if err != nil {
		return nil, fmt.Errorf("goda-voicevox: %w", err)
	}
	styles, err := p.stylesOf(paths.Models)
	if err != nil {
		return nil, fmt.Errorf("goda-voicevox: %w", err)
	}
	items := make([]styleItem, 0, len(styles))
	for _, s := range styles {
		items = append(items, styleItem{ID: s.ID, Label: s.Label()})
	}
	return sdk.Generic(items)
}

// request is what a job of speak or save needs.
type request struct {
	paths Paths
	texts []Text
}

// prepare checks a request before its job starts, so that its errors are
// those of the request. The dictionary is read again every time, so that an
// edit of it is used at once.
func (p *Plugin) prepare(c Config, sp Speech) (request, error) {
	id := sp.Style
	p.cache.setLimit(c.CacheSize << 20)
	dict, err := LoadDictionary(c.Dictionary)
	if err != nil {
		return request{}, fmt.Errorf("goda-voicevox: %w", err)
	}
	paths, err := Resolve(c)
	if err != nil {
		return request{}, fmt.Errorf("goda-voicevox: %w", err)
	}
	styles, err := p.stylesOf(paths.Models)
	if err != nil {
		return request{}, fmt.Errorf("goda-voicevox: %w", err)
	}
	cast := NewCast(styles)
	tuning, err := NewTuning(c.Params, c.SpeakerParams, cast)
	if err != nil {
		return request{}, fmt.Errorf("goda-voicevox: %w", err)
	}
	for _, s := range styles {
		if s.ID == id {
			texts := Texts(Shape(sp.Lines, sp.Mode, sp.First), dict, cast, s)
			if len(texts) == 0 {
				return request{}, errors.New("goda-voicevox: no text to read")
			}
			for i := range texts {
				texts[i].Params = tuning.Of(texts[i].Style)
			}
			return request{paths: paths, texts: texts}, nil
		}
	}
	return request{}, fmt.Errorf("goda-voicevox: no talk style %d in %s (see :GodaVoicevoxSpeaker)", id, paths.Models)
}

func (p *Plugin) stylesOf(models string) ([]Style, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.styles[models]; ok {
		return s, nil
	}
	s, err := LoadStyles(models)
	if err != nil {
		return nil, err
	}
	p.styles[models] = s
	return s, nil
}

// start runs job in the background, after the jobs before it. done, when
// it is not nil, is called once the job ends, run or not.
func (p *Plugin) start(ctx context.Context, h sdk.Host, paths Paths, job func(context.Context, synthesizer) error, done func()) {
	p.wg.Add(1)
	run := func() {
		defer p.wg.Done()
		p.job.Lock()
		defer p.job.Unlock()
		if done != nil {
			defer done()
		}
		if ctx.Err() != nil {
			return
		}
		e, err := p.engineFor(paths)
		if err == nil {
			err = job(ctx, cachedSynthesizer{synthesizer: e, cache: p.cache})
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			p.message(h, "error", err.Error())
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue = append(p.queue, run)
	if !p.working {
		p.working = true
		go p.work()
	}
}

func (p *Plugin) work() {
	for {
		p.mu.Lock()
		if len(p.queue) == 0 {
			p.working = false
			p.mu.Unlock()
			return
		}
		run := p.queue[0]
		p.queue[0] = nil
		p.queue = p.queue[1:]
		p.mu.Unlock()
		run()
	}
}

// engineFor is called with p.job held. VOICEVOX CORE cannot be unloaded from
// the process, so other files need another process.
func (p *Plugin) engineFor(paths Paths) (synthesizer, error) {
	if p.engine != nil {
		if paths != p.enginePaths {
			return nil, errors.New("the VOICEVOX CORE files changed; restart the binary with :call goda#stop('voicevox')")
		}
		return p.engine, nil
	}
	e, err := p.OpenEngine(paths)
	if err != nil {
		return nil, err
	}
	p.engine, p.enginePaths = e, paths
	return e, nil
}

func (p *Plugin) message(h sdk.Host, kind, msg string) {
	if h == nil {
		return
	}
	if !strings.HasPrefix(msg, "goda-voicevox: ") {
		msg = "goda-voicevox: " + msg
	}
	_ = h.Notify(p.base, "goda_voicevox#_message", kind, msg)
}

// Text is a line to read: Index is its place in the lines it was taken
// from.
type Text struct {
	Index  int
	Text   string
	Style  Style
	Params Params
}

// Texts are the lines that have something to read, with the words of dict
// replaced and trimmed: VOICEVOX CORE reads one at a time, so the first is
// heard before the next is made. A line of a speaker of cast is read by
// them, the others by def. The speaker is found before the words are
// replaced, so that a word of the dictionary does not hide a name.
func Texts(lines []string, dict *Dictionary, cast Cast, def Style) []Text {
	var texts []Text
	for i, l := range lines {
		s, words, ok := cast.Parse(l)
		if !ok {
			s, words = def, l
		}
		if t := strings.TrimSpace(dict.Replace(words)); t != "" {
			texts = append(texts, Text{Index: i, Text: t, Style: s})
		}
	}
	return texts
}
