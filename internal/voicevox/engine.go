package voicevox

import (
	"fmt"
	"io"

	"github.com/aethiopicuschan/nanoda/v2"
)

// engine is VOICEVOX CORE with the models loaded so far. It is not safe for
// concurrent use.
type engine struct {
	paths  Paths
	synth  *nanoda.Synthesizer
	loaded map[string]bool
}

func openEngine(p Paths) (*engine, error) {
	// VOICEVOX CORE loads ONNX Runtime by its file name alone, which the
	// library search path does not find in the downloader's layout (it is in
	// a directory of its own). A library loaded already is used instead.
	if err := preload(p.ONNXRuntime); err != nil {
		return nil, fmt.Errorf("load %s: %w", p.ONNXRuntime, err)
	}
	vv, err := nanoda.New(p.Core, p.Dict, p.Models)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", p.Core, err)
	}
	synth, err := vv.NewSynthesizer()
	if err != nil {
		return nil, fmt.Errorf("VOICEVOX CORE %s: %w", vv.Version(), err)
	}
	return &engine{paths: p, synth: synth, loaded: map[string]bool{}}, nil
}

// Loading every model at the start would take seconds and much memory: a
// model is loaded when one of its styles is used first.
func (e *engine) load(model string) error {
	if e.loaded[model] {
		return nil
	}
	if err := e.synth.LoadVoiceModel(model); err != nil {
		return fmt.Errorf("load %s: %w", model, err)
	}
	e.loaded[model] = true
	return nil
}

// synthesize returns a WAV of text read as style s with p, streamed when
// VOICEVOX CORE and the model support it.
func (e *engine) synthesize(text string, s Style, p Params, stream bool) (io.ReadCloser, error) {
	if err := e.load(s.Model); err != nil {
		return nil, err
	}
	opts := p.options()
	if stream {
		// It fails before 0.17.1 and with a model of VVM format 1; Tts
		// works with both.
		if rc, err := e.synth.TtsStream(text, nanoda.StyleId(s.ID), opts...); err == nil {
			return rc, nil
		}
	}
	return e.synth.Tts(text, nanoda.StyleId(s.ID), opts...)
}

func (e *engine) close() { e.synth.Close() }
