package voicevox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/aethiopicuschan/nanoda/v2"
)

// Params adjust how a style reads. A field left nil keeps what VOICEVOX
// CORE chooses for the text and the style.
type Params struct {
	// Speed is 1 for normal; larger is faster.
	Speed *float64 `json:"speed"`
	// Pitch is 0 for normal; positive is higher.
	Pitch *float64 `json:"pitch"`
	// Intonation is 1 for normal; 0 is flat.
	Intonation *float64 `json:"intonation"`
	// Volume is 1 for normal.
	Volume *float64 `json:"volume"`
	// PrePhoneme and PostPhoneme are the silence before and after a line, in
	// seconds.
	PrePhoneme  *float64 `json:"pre_phoneme"`
	PostPhoneme *float64 `json:"post_phoneme"`
}

// A misspelt key would otherwise be dropped without a word, and the user
// would wonder why the voice does not change.
func (p *Params) UnmarshalJSON(b []byte) error {
	type plain Params
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var v plain
	if err := d.Decode(&v); err != nil {
		return fmt.Errorf("%w (the keys are speed, pitch, intonation, volume, pre_phoneme and post_phoneme)", err)
	}
	*p = Params(v)
	return nil
}

type paramField struct {
	name string
	v    *float64
}

func (p Params) fields() []paramField {
	return []paramField{
		{"speed", p.Speed},
		{"pitch", p.Pitch},
		{"intonation", p.Intonation},
		{"volume", p.Volume},
		{"pre_phoneme", p.PrePhoneme},
		{"post_phoneme", p.PostPhoneme},
	}
}

// Over returns p with the fields it leaves nil taken from base.
func (p Params) Over(base Params) Params {
	pick := func(a, b *float64) *float64 {
		if a != nil {
			return a
		}
		return b
	}
	return Params{
		Speed:       pick(p.Speed, base.Speed),
		Pitch:       pick(p.Pitch, base.Pitch),
		Intonation:  pick(p.Intonation, base.Intonation),
		Volume:      pick(p.Volume, base.Volume),
		PrePhoneme:  pick(p.PrePhoneme, base.PrePhoneme),
		PostPhoneme: pick(p.PostPhoneme, base.PostPhoneme),
	}
}

// Validate refuses what VOICEVOX CORE would fail on in the middle of a
// speech. A speed of 0 is worse: it aborts the whole process.
func (p Params) Validate() error {
	for _, f := range p.fields() {
		if f.v == nil {
			continue
		}
		v := *f.v
		switch {
		case math.IsNaN(v) || math.IsInf(v, 0):
			return fmt.Errorf("%s is %v", f.name, v)
		case f.name == "speed" && v <= 0:
			return fmt.Errorf("speed must be larger than 0: %v", v)
		case (f.name == "volume" || f.name == "pre_phoneme" || f.name == "post_phoneme") && v < 0:
			return fmt.Errorf("%s must not be negative: %v", f.name, v)
		}
	}
	return nil
}

func (p Params) options() []nanoda.TtsOption {
	var opts []nanoda.TtsOption
	add := func(v *float64, opt func(float64) nanoda.TtsOption) {
		if v != nil {
			opts = append(opts, opt(*v))
		}
	}
	add(p.Speed, nanoda.WithSpeedScale)
	add(p.Pitch, nanoda.WithPitchScale)
	add(p.Intonation, nanoda.WithIntonationScale)
	add(p.Volume, nanoda.WithVolumeScale)
	add(p.PrePhoneme, nanoda.WithPrePhonemeLength)
	add(p.PostPhoneme, nanoda.WithPostPhonemeLength)
	return opts
}

// key tells Params apart by their values, which the pointers do not.
func (p Params) key() string {
	var b strings.Builder
	for i, f := range p.fields() {
		if i > 0 {
			b.WriteByte(',')
		}
		if f.v != nil {
			b.WriteString(strconv.FormatFloat(*f.v, 'g', -1, 64))
		}
	}
	return b.String()
}

// Tuning gives the Params of each style: those of its label over those of
// its speaker, over the base.
type Tuning struct {
	base     Params
	speakers map[string]Params
}

// NewTuning checks every Params, and that speakers are known to cast: a
// name misspelt would leave its voice as it is without a word.
func NewTuning(base Params, speakers map[string]Params, cast Cast) (Tuning, error) {
	if err := base.Validate(); err != nil {
		return Tuning{}, fmt.Errorf("g:goda_voicevox#params: %w", err)
	}
	names := make([]string, 0, len(speakers))
	for name := range speakers {
		names = append(names, name)
	}
	sort.Strings(names)
	t := Tuning{base: base, speakers: map[string]Params{}}
	for _, name := range names {
		key := normalizeName(name)
		if _, ok := cast[key]; !ok {
			return Tuning{}, fmt.Errorf("g:goda_voicevox#speaker_params: no speaker %s (see :GodaVoicevoxSpeaker)", name)
		}
		if err := speakers[name].Validate(); err != nil {
			return Tuning{}, fmt.Errorf("g:goda_voicevox#speaker_params[%s]: %w", name, err)
		}
		t.speakers[key] = speakers[name].Over(t.speakers[key])
	}
	return t, nil
}

// Of returns the Params style s reads with.
func (t Tuning) Of(s Style) Params {
	return t.speakers[s.Label()].Over(t.speakers[s.Speaker].Over(t.base))
}
