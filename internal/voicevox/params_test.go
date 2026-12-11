package voicevox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/raa0121/goda-voicevox.vim/internal/audio"
)

func f(v float64) *float64 { return &v }

func TestParamsJSON(t *testing.T) {
	var p Params
	if err := json.Unmarshal([]byte(`{"speed": 1.2, "pitch": 0, "post_phoneme": 1}`), &p); err != nil {
		t.Fatal(err)
	}
	if got := p.key(); got != "1.2,0,,,,1" {
		t.Errorf("key = %q", got)
	}
	err := json.Unmarshal([]byte(`{"speeed": 1.2}`), &p)
	if err == nil || !strings.Contains(err.Error(), "speeed") {
		t.Errorf("a misspelt key: %v", err)
	}
}

func TestParamsValidate(t *testing.T) {
	for _, tc := range []struct {
		p  Params
		ok bool
	}{
		{Params{}, true},
		{Params{Speed: f(0.5), Pitch: f(-0.1), Intonation: f(0), Volume: f(0), PrePhoneme: f(0), PostPhoneme: f(0)}, true},
		{Params{Speed: f(0)}, false},
		{Params{Speed: f(-1)}, false},
		{Params{Volume: f(-0.1)}, false},
		{Params{PostPhoneme: f(-1)}, false},
		{Params{Pitch: f(math.NaN())}, false},
		{Params{Intonation: f(math.Inf(1))}, false},
	} {
		if err := tc.p.Validate(); (err == nil) != tc.ok {
			t.Errorf("Validate(%s) = %v", tc.p.key(), err)
		}
	}
}

func TestTuning(t *testing.T) {
	zunda := Style{ID: 3, Speaker: "ずんだもん", Style: "ノーマル"}
	amaama := Style{ID: 1, Speaker: "ずんだもん", Style: "あまあま"}
	metan := Style{ID: 2, Speaker: "四国めたん", Style: "ノーマル"}
	cast := NewCast([]Style{zunda, amaama, metan})
	tu, err := NewTuning(Params{Speed: f(1.1), Volume: f(0.8)}, map[string]Params{
		"ずんだもん":       {Speed: f(1.3), Pitch: f(0.05)},
		"ずんだもん(あまあま)": {Pitch: f(0.1)},
	}, cast)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		s    Style
		want string
	}{
		{metan, "1.1,,,0.8,,"},
		{zunda, "1.3,0.05,,0.8,,"},
		{amaama, "1.3,0.1,,0.8,,"},
	} {
		if got := tu.Of(tc.s).key(); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.s.Label(), got, tc.want)
		}
	}

	if _, err := NewTuning(Params{}, map[string]Params{"ずんだもん（ツンツン）": {}}, cast); err == nil || !strings.Contains(err.Error(), "ツンツン") {
		t.Errorf("an unknown speaker: %v", err)
	}
	if _, err := NewTuning(Params{}, map[string]Params{"ずんだもん": {Speed: f(0)}}, cast); err == nil || !strings.Contains(err.Error(), "speaker_params[ずんだもん]") {
		t.Errorf("a speed of 0: %v", err)
	}
	if _, err := NewTuning(Params{Speed: f(0)}, nil, cast); err == nil || !strings.Contains(err.Error(), "g:goda_voicevox#params") {
		t.Errorf("a speed of 0: %v", err)
	}
}

func TestSpeakWithParams(t *testing.T) {
	dir := downloaderDir(t)
	p, e := newPlugin(t, func(_ context.Context, _ audio.Format, pcm io.Reader) error {
		_, err := io.ReadAll(pcm)
		return err
	})
	h := &fakeHost{reading: make(chan string, 20)}
	c := cfg(dir)
	c["cache_size"] = int64(1)
	c["params"] = map[string]any{"speed": 1.5}
	c["speaker_params"] = map[string]any{"ずんだもん": map[string]any{"pitch": 0.1}}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{c, speech(2, 1, "地の文", "ずんだもん「台詞」")}); err != nil {
		t.Fatal(err)
	}
	for got := ""; got != "1:-1"; got = <-h.reading {
	}
	// The same text read with other params is made again.
	c["params"] = map[string]any{"speed": 0.8}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{c, speech(2, 2, "地の文")}); err != nil {
		t.Fatal(err)
	}
	for got := ""; got != "2:-1"; got = <-h.reading {
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if got, want := fmt.Sprint(e.params), "[1.5,,,,, 1.5,0.1,,,, 0.8,,,,,]"; got != want {
		t.Errorf("params = %s, want %s", got, want)
	}

	c["params"] = map[string]any{"speed": int64(0)}
	if _, err := p.Handlers()["speak"](context.Background(), h, []any{c, speech(2, 3, "あ")}); err == nil {
		t.Error("a speed of 0 is taken")
	}
}
