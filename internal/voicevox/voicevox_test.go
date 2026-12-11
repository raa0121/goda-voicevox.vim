package voicevox

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/raa0121/goda-voicevox.vim/internal/audio"
)

const metas0 = `[
  {"name": "四国めたん", "styles": [{"name": "ノーマル", "id": 2, "type": "streaming_talk"}, {"name": "ハミング", "id": 3000, "type": "frame_decode"}]},
  {"name": "ずんだもん", "styles": [{"name": "ノーマル", "id": 3}, {"name": "あまあま", "id": 1, "type": "talk"}]}
]`

func writeVVM(t *testing.T, path, metas string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("metas.json")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, metas)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// The layout of the downloader's output.
func downloaderDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{
		"c_api/voicevox_core-x-0.17.1/lib",
		"onnxruntime/lib",
		"dict/open_jtalk_dic_utf_8-1.11",
		"models/vvms",
	} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	touch := func(p string) {
		if err := os.WriteFile(filepath.Join(dir, p), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	touch("c_api/voicevox_core-x-0.17.1/lib/" + coreName())
	onnx := map[bool]string{true: "voicevox_onnxruntime.dll", false: "libvoicevox_onnxruntime.so.1.17.3"}[coreName() == "voicevox_core.dll"]
	if coreName() == "libvoicevox_core.dylib" {
		onnx = "libvoicevox_onnxruntime.1.17.3.dylib"
	}
	touch("onnxruntime/lib/" + onnx)
	writeVVM(t, filepath.Join(dir, "models/vvms/0.vvm"), metas0)
	return dir
}

func TestResolve(t *testing.T) {
	dir := downloaderDir(t)
	p, err := Resolve(Config{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p.Core) != coreName() {
		t.Errorf("core = %s", p.Core)
	}
	if !isONNXRuntime(filepath.Base(p.ONNXRuntime)) {
		t.Errorf("onnxruntime = %s", p.ONNXRuntime)
	}
	if filepath.Base(p.Dict) != "open_jtalk_dic_utf_8-1.11" {
		t.Errorf("dict = %s", p.Dict)
	}
	if p.Models != filepath.Join(dir, "models", "vvms") {
		t.Errorf("models = %s", p.Models)
	}

	override := filepath.Join(dir, "elsewhere.dll")
	p, err = Resolve(Config{Dir: dir, Core: override})
	if err != nil {
		t.Fatal(err)
	}
	if p.Core != override {
		t.Errorf("core = %s, want %s", p.Core, override)
	}
}

func TestResolveErrors(t *testing.T) {
	if _, err := Resolve(Config{}); err == nil || !strings.Contains(err.Error(), "g:goda_voicevox#dir") {
		t.Errorf("no dir: %v", err)
	}
	dir := downloaderDir(t)
	os.Remove(filepath.Join(dir, "models/vvms/0.vvm"))
	if _, err := Resolve(Config{Dir: dir}); err == nil || !strings.Contains(err.Error(), "voice models") {
		t.Errorf("no models: %v", err)
	}
}

func TestLoadStyles(t *testing.T) {
	dir := downloaderDir(t)
	styles, err := LoadStyles(filepath.Join(dir, "models/vvms"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range styles {
		got = append(got, s.Label())
	}
	// By ID, the singing style left out, a style with no type taken as talk.
	want := []string{"ずんだもん（あまあま）", "四国めたん（ノーマル）", "ずんだもん（ノーマル）"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("styles = %v, want %v", got, want)
	}
}

func TestTexts(t *testing.T) {
	dict := newDictionary(map[string]string{"vim": "ヴィム", "消える": ""})
	def := Style{ID: 3}
	got := Texts([]string{"  こんにちは ", "", " \t", "Vimなのだ", " 消える "}, dict, nil, def)
	want := []Text{{Index: 0, Text: "こんにちは", Style: def}, {Index: 3, Text: "ヴィムなのだ", Style: def}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("texts = %v, want %v", got, want)
	}
}

// fakeEngine makes a WAV whose PCM is the text.
type fakeEngine struct {
	mu     sync.Mutex
	texts  []string
	styles []uint32
	params []string
	closed bool
}

func (e *fakeEngine) synthesize(text string, s Style, p Params, _ bool) (io.ReadCloser, error) {
	e.mu.Lock()
	e.texts = append(e.texts, text)
	e.styles = append(e.styles, s.ID)
	e.params = append(e.params, p.key())
	e.mu.Unlock()
	var b bytes.Buffer
	audio.WriteWAV(&b, audio.Format{SampleRate: 24000, ChannelCount: 1, BitsPerSample: 16}, []byte(text))
	return io.NopCloser(&b), nil
}

func (e *fakeEngine) close() { e.closed = true }

type fakeHost struct {
	mu       sync.Mutex
	messages []string
	// reading gets the arguments of goda_voicevox#_reading, as "id:index".
	reading chan string
}

func (h *fakeHost) Meta() sdk.Meta { return sdk.Meta{Host: sdk.HostNone} }

func (h *fakeHost) Call(context.Context, string, ...any) (any, error) {
	return nil, errors.New("no editor")
}

func (h *fakeHost) Notify(_ context.Context, fn string, args ...any) error {
	if fn == "goda_voicevox#_reading" && len(args) == 2 {
		if h.reading != nil {
			h.reading <- fmt.Sprintf("%v:%v", args[0], args[1])
		}
		return nil
	}
	if fn != "goda_voicevox#_message" || len(args) != 2 {
		return errors.New("unexpected notification " + fn)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messages = append(h.messages, args[0].(string)+": "+args[1].(string))
	return nil
}

func (h *fakeHost) Eval(context.Context, string) (any, error) { return nil, errors.New("no editor") }

func (h *fakeHost) Cmd(context.Context, string) error { return errors.New("no editor") }

func (h *fakeHost) notified() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.messages...)
}

func newPlugin(t *testing.T, play func(context.Context, audio.Format, io.Reader) error) (*Plugin, *fakeEngine) {
	t.Helper()
	p := New()
	e := &fakeEngine{}
	var opened bool
	p.OpenEngine = func(Paths) (synthesizer, error) {
		opened = true
		return e, nil
	}
	p.Play = play
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := p.Close(ctx); err != nil {
			t.Errorf("Close: %v", err)
		}
		if opened && !e.closed {
			t.Error("the engine is not closed")
		}
	})
	return p, e
}

// As the editor sends them: objects are map[string]any, integers int64.
func cfg(dir string) map[string]any { return map[string]any{"dir": dir} }

// speech is a Speech as the editor sends it.
func speech(style, id int, text ...string) map[string]any {
	return map[string]any{"style": int64(style), "id": int64(id), "lines": lines(text...), "mode": "plain", "first": int64(0)}
}

func withDict(c map[string]any, files ...string) map[string]any {
	c["dictionary"] = lines(files...)
	return c
}

func lines(s ...string) []any {
	l := make([]any, len(s))
	for i, v := range s {
		l[i] = v
	}
	return l
}

func TestSpeakPlaysEachLine(t *testing.T) {
	dir := downloaderDir(t)
	played := make(chan string, 10)
	p, _ := newPlugin(t, func(_ context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		played <- string(b)
		return nil
	})
	h := &fakeHost{}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), speech(3, 1, "一行目", "", "二行目")}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"一行目", "二行目"} {
		select {
		case got := <-played:
			if got != want {
				t.Errorf("played %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%q was not played", want)
		}
	}
}

func TestSpeakStopsThePrevious(t *testing.T) {
	dir := downloaderDir(t)
	started := make(chan string, 10)
	stopped := make(chan string, 10)
	p, _ := newPlugin(t, func(ctx context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		started <- string(b)
		if string(b) == "長い" {
			<-ctx.Done()
			stopped <- string(b)
			return ctx.Err()
		}
		return nil
	})
	h := &fakeHost{}
	speak := p.Handlers()["speak"]
	if _, err := speak(context.Background(), h, []any{cfg(dir), speech(3, 1, "長い", "続き")}); err != nil {
		t.Fatal(err)
	}
	if got := <-started; got != "長い" {
		t.Fatalf("started %q", got)
	}
	if _, err := speak(context.Background(), h, []any{cfg(dir), speech(3, 2, "次")}); err != nil {
		t.Fatal(err)
	}
	if got := <-stopped; got != "長い" {
		t.Fatalf("stopped %q", got)
	}
	select {
	case got := <-started:
		if got != "次" {
			t.Errorf("played %q after the stop, want 次", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the next speech did not start")
	}
	if m := h.notified(); len(m) != 0 {
		t.Errorf("messages: %v", m)
	}
}

func TestStop(t *testing.T) {
	dir := downloaderDir(t)
	started := make(chan string, 10)
	stopped := make(chan struct{})
	p, _ := newPlugin(t, func(ctx context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		started <- string(b)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	})
	h := &fakeHost{}
	if _, err := p.Handlers()["stop"](context.Background(), h, nil); err != nil {
		t.Fatalf("stop with nothing read: %v", err)
	}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), speech(3, 1, "一", "二")}); err != nil {
		t.Fatal(err)
	}
	if got := <-started; got != "一" {
		t.Fatalf("started %q", got)
	}
	if _, err := p.Handlers()["stop"](context.Background(), h, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("not stopped")
	}
	// The rest of the lines are not read.
	select {
	case got := <-started:
		t.Errorf("played %q after the stop", got)
	case <-time.After(200 * time.Millisecond):
	}
	if m := h.notified(); len(m) != 0 {
		t.Errorf("messages: %v", m)
	}
}

func TestSpeakErrors(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, func(context.Context, audio.Format, io.Reader) error { return nil })
	speak := p.Handlers()["speak"]
	for name, params := range map[string][]any{
		"no text":       {cfg(dir), speech(3, 1, " ", "")},
		"no style":      {cfg(dir), speech(99, 1, "あ")},
		"no dir":        {cfg(""), speech(3, 1, "あ")},
		"bad params":    {cfg(dir), map[string]any{"style": "3", "lines": lines("あ")}},
		"no dictionary": {withDict(cfg(dir), filepath.Join(dir, "none.tsv")), speech(3, 1, "あ")},
		"no speech":     {cfg(dir)},
	} {
		if _, err := speak(context.Background(), &fakeHost{}, params); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSaveJoinsTheLines(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, func(context.Context, audio.Format, io.Reader) error { return nil })
	h := &fakeHost{}
	out := filepath.Join(t.TempDir(), "out.wav")
	c := cfg(dir)
	c["credit_file"] = true
	if _, err := p.Handlers()["save"](context.Background(), h, []any{c, speech(1, 0, "あ", "四国めたん「い」", "う"), out}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(h.notified()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m := h.notified(); len(m) != 1 || !strings.Contains(m[0], "wrote "+out) {
		t.Fatalf("messages: %v", m)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, pcm, err := audio.ReadHeader(f)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(pcm); string(b) != "あいう" {
		t.Errorf("pcm = %q", b)
	}
	wav, _ := os.ReadFile(out)
	if !bytes.Contains(wav, []byte("IART\x33\x00\x00\x00VOICEVOX:ずんだもん, VOICEVOX:四国めたん\x00")) {
		t.Errorf("no credit in the WAV file")
	}
	txt, err := os.ReadFile(strings.TrimSuffix(out, ".wav") + ".txt")
	if err != nil || string(txt) != "VOICEVOX:ずんだもん\nVOICEVOX:四国めたん\n" {
		t.Errorf("credit file %q, %v", txt, err)
	}
}

func TestSaveWithoutCreditFile(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, func(context.Context, audio.Format, io.Reader) error { return nil })
	h := &fakeHost{}
	out := filepath.Join(t.TempDir(), "out.wav")
	if _, err := p.Handlers()["save"](context.Background(), h, []any{cfg(dir), speech(1, 0, "あ"), out}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(h.notified()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m := h.notified(); len(m) != 1 || m[0] != "info: goda-voicevox: wrote "+out+" (VOICEVOX:ずんだもん)" {
		t.Fatalf("messages: %v", m)
	}
	if _, err := os.Stat(CreditPath(out)); !os.IsNotExist(err) {
		t.Errorf("credit file: %v", err)
	}
}

func TestCreditPath(t *testing.T) {
	for in, want := range map[string]string{
		"a/b.wav":   "a/b.txt",
		"a/b":       "a/b.txt",
		"a/b.txt":   "a/b.txt.txt",
		"a/b.c.wav": "a/b.c.txt",
	} {
		if got := CreditPath(in); got != want {
			t.Errorf("CreditPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJobErrorsAreTold(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, func(context.Context, audio.Format, io.Reader) error { return nil })
	p.OpenEngine = func(Paths) (synthesizer, error) { return nil, errors.New("broken core") }
	h := &fakeHost{}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), speech(3, 1, "あ")}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(h.notified()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m := h.notified(); len(m) != 1 || m[0] != "error: goda-voicevox: broken core" {
		t.Errorf("messages: %v", m)
	}
}

func TestSpeakers(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, nil)
	got, err := p.Handlers()["speakers"](context.Background(), &fakeHost{}, []any{cfg(dir)})
	if err != nil {
		t.Fatal(err)
	}
	items, ok := got.([]any)
	if !ok || len(items) != 3 {
		t.Fatalf("speakers = %#v", got)
	}
	first := items[0].(map[string]any)
	if first["label"] != "ずんだもん（あまあま）" {
		t.Errorf("first = %v", first)
	}
}

func TestSpeakTellsTheLineRead(t *testing.T) {
	dir := downloaderDir(t)
	dict := filepath.Join(dir, "dict.tsv")
	if err := os.WriteFile(dict, []byte("goda\tゴーダ\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	played := make(chan string, 10)
	p, _ := newPlugin(t, func(_ context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		played <- string(b)
		return nil
	})
	h := &fakeHost{reading: make(chan string, 10)}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{withDict(cfg(dir), dict), speech(3, 7, "", "Goda", "", "です")}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"7:1", "7:3", "7:-1"} {
		select {
		case got := <-h.reading:
			if got != want {
				t.Errorf("reading %s, want %s", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s was not told", want)
		}
	}
	if got := <-played; got != "ゴーダ" {
		t.Errorf("played %q, want ゴーダ", got)
	}
}

func TestStoppedSpeechEnds(t *testing.T) {
	dir := downloaderDir(t)
	p, _ := newPlugin(t, func(ctx context.Context, _ audio.Format, _ io.Reader) error {
		<-ctx.Done()
		return ctx.Err()
	})
	h := &fakeHost{reading: make(chan string, 10)}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), speech(3, 1, "一", "二")}); err != nil {
		t.Fatal(err)
	}
	if got := <-h.reading; got != "1:0" {
		t.Fatalf("reading %s", got)
	}
	if _, err := p.Handlers()["stop"](context.Background(), h, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-h.reading:
		if got != "1:-1" {
			t.Errorf("reading %s after the stop, want 1:-1", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the end was not told")
	}
}

func TestSpeakShapesMarkdown(t *testing.T) {
	dir := downloaderDir(t)
	played := make(chan string, 10)
	p, _ := newPlugin(t, func(_ context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		played <- string(b)
		return nil
	})
	h := &fakeHost{reading: make(chan string, 10)}
	sp := speech(3, 1, "# 見出し", "```", "コード", "```", "**本文**")
	sp["mode"] = "markdown"
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), sp}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1:0", "1:4", "1:-1"} {
		if got := <-h.reading; got != want {
			t.Errorf("reading %s, want %s", got, want)
		}
	}
	for _, want := range []string{"見出し", "本文"} {
		if got := <-played; got != want {
			t.Errorf("played %q, want %q", got, want)
		}
	}
}

func TestSpeakScript(t *testing.T) {
	dir := downloaderDir(t)
	p, e := newPlugin(t, func(context.Context, audio.Format, io.Reader) error { return nil })
	h := &fakeHost{reading: make(chan string, 10)}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{cfg(dir), speech(3, 1, "四国めたん「やっほー」", "ずんだもん（あまあま）「なのだ」", "地の文")}); err != nil {
		t.Fatal(err)
	}
	for got := ""; got != "1:-1"; got = <-h.reading {
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if fmt.Sprint(e.styles) != "[2 1 3]" || strings.Join(e.texts, "|") != "やっほー|なのだ|地の文" {
		t.Errorf("styles %v, texts %q", e.styles, e.texts)
	}
}

func TestSpeakQueue(t *testing.T) {
	dir := downloaderDir(t)
	started := make(chan string, 10)
	release := make(chan struct{})
	p, _ := newPlugin(t, func(ctx context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		started <- string(b)
		if string(b) == "長い" {
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	h := &fakeHost{reading: make(chan string, 20)}
	speak := p.Handlers()["speak"]
	queued := func(id int, text ...string) map[string]any {
		sp := speech(3, id, text...)
		sp["queue"] = true
		return sp
	}
	if _, err := speak(context.Background(), h, []any{cfg(dir), speech(3, 1, "長い")}); err != nil {
		t.Fatal(err)
	}
	if got := <-started; got != "長い" {
		t.Fatalf("started %q", got)
	}
	// Queued speeches wait for the one being read, in their order.
	for i, text := range []string{"二", "三", "四"} {
		if _, err := speak(context.Background(), h, []any{cfg(dir), queued(i+2, text)}); err != nil {
			t.Fatal(err)
		}
	}
	close(release)
	for _, want := range []string{"二", "三", "四"} {
		select {
		case got := <-started:
			if got != want {
				t.Errorf("played %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%q was not played", want)
		}
	}
}

// A speech that is not queued stops those waiting too.
func TestSpeakStopsTheQueued(t *testing.T) {
	dir := downloaderDir(t)
	started := make(chan string, 10)
	p, _ := newPlugin(t, func(ctx context.Context, _ audio.Format, pcm io.Reader) error {
		b, _ := io.ReadAll(pcm)
		started <- string(b)
		if string(b) == "長い" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	})
	h := &fakeHost{reading: make(chan string, 20)}
	speak := p.Handlers()["speak"]
	if _, err := speak(context.Background(), h, []any{cfg(dir), speech(3, 1, "長い")}); err != nil {
		t.Fatal(err)
	}
	<-started
	sp := speech(3, 2, "待つ")
	sp["queue"] = true
	if _, err := speak(context.Background(), h, []any{cfg(dir), sp}); err != nil {
		t.Fatal(err)
	}
	if _, err := speak(context.Background(), h, []any{cfg(dir), speech(3, 3, "次")}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-started:
		if got != "次" {
			t.Errorf("played %q, want 次", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the next speech did not start")
	}
	ended := map[string]bool{}
	for len(ended) < 3 {
		select {
		case r := <-h.reading:
			if strings.HasSuffix(r, ":-1") {
				ended[r] = true
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("ended: %v", ended)
		}
	}
}
