package voicevox

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
)

// Style is one voice: a speaker in one of its styles.
type Style struct {
	ID      uint32 `json:"id"`
	Speaker string `json:"speaker"`
	Style   string `json:"style"`
	// Model is the .vvm file the style is in.
	Model string `json:"model"`
}

// Label is how the style is shown and chosen in Vim.
func (s Style) Label() string { return s.Speaker + "（" + s.Style + "）" }

type meta struct {
	Name   string `json:"name"`
	Styles []struct {
		Name string `json:"name"`
		ID   uint32 `json:"id"`
		Type string `json:"type"`
	} `json:"styles"`
}

// The styles that read text: "talk" in VVM format 1, "streaming_talk" in
// format 2, and no type in older models. The singing ones ("sing",
// "frame_decode", ...) cannot.
var talkTypes = map[string]bool{"": true, "talk": true, "streaming_talk": true}

// LoadStyles lists the talk styles of the voice models in dir, by ID. A VVM
// file is a zip archive with the speakers in metas.json: they are read
// without VOICEVOX CORE, which does not load a model until it is used.
func LoadStyles(dir string) ([]Style, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.vvm"))
	if err != nil {
		return nil, err
	}
	var styles []Style
	for _, f := range files {
		metas, err := readMetas(f)
		if err != nil {
			return nil, err
		}
		for _, m := range metas {
			for _, s := range m.Styles {
				if !talkTypes[s.Type] {
					continue
				}
				styles = append(styles, Style{ID: s.ID, Speaker: m.Name, Style: s.Name, Model: f})
			}
		}
	}
	sort.Slice(styles, func(i, j int) bool { return styles[i].ID < styles[j].ID })
	return styles, nil
}

func readMetas(vvm string) ([]meta, error) {
	zr, err := zip.OpenReader(vvm)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", vvm, err)
	}
	defer zr.Close()
	f, err := zr.Open("metas.json")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", vvm, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("%s: metas.json: %w", vvm, err)
	}
	var metas []meta
	if err := json.Unmarshal(data, &metas); err != nil {
		return nil, fmt.Errorf("%s: metas.json: %w", vvm, err)
	}
	return metas, nil
}
