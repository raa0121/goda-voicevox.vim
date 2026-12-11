package voicevox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config is what the Vim script sends with every request: the variables
// g:goda_voicevox#*.
type Config struct {
	// Dir is the output directory of the VOICEVOX CORE downloader; the
	// others are found under it unless they are set.
	Dir string `json:"dir"`
	// Core is the C API library (voicevox_core.dll).
	Core string `json:"core"`
	// ONNXRuntime is the ONNX Runtime library (voicevox_onnxruntime.dll).
	ONNXRuntime string `json:"onnxruntime"`
	// Dict is the Open JTalk dictionary directory.
	Dict string `json:"dict"`
	// Models is the directory of the voice models (*.vvm).
	Models string `json:"models"`
	// Dictionary are the files of the readings of words; see Dictionary.
	Dictionary []string `json:"dictionary"`
	// CreditFile makes save write the credits in a text file too.
	CreditFile bool `json:"credit_file"`
	// CacheSize is the size in MiB of the WAV kept of the texts read last,
	// to read them again without making them.
	CacheSize int `json:"cache_size"`
	// Params adjust how every style reads.
	Params Params `json:"params"`
	// SpeakerParams adjust how the styles of a speaker, or a style, read:
	// keyed by a name of Cast, over Params.
	SpeakerParams map[string]Params `json:"speaker_params"`
}

// Paths are the files VOICEVOX CORE needs.
type Paths struct {
	Core        string
	ONNXRuntime string
	Dict        string
	Models      string
}

// The libraries are a few levels down in the downloader's output
// (c_api/voicevox_core-windows-x64-0.17.1/lib/voicevox_core.dll).
const maxDepth = 4

// Resolve finds what c leaves unset under c.Dir.
func Resolve(c Config) (Paths, error) {
	p := Paths{Core: c.Core, ONNXRuntime: c.ONNXRuntime, Dict: c.Dict, Models: c.Models}
	if p.Core != "" && p.ONNXRuntime != "" && p.Dict != "" && p.Models != "" {
		return p, nil
	}
	if c.Dir == "" {
		return Paths{}, errors.New("g:goda_voicevox#dir is not set (the output directory of the VOICEVOX CORE downloader)")
	}
	if fi, err := os.Stat(c.Dir); err != nil || !fi.IsDir() {
		return Paths{}, fmt.Errorf("g:goda_voicevox#dir: %s is not a directory", c.Dir)
	}
	find := func(dst *string, sub, what string, match func(name string, isDir bool) bool) error {
		if *dst != "" {
			return nil
		}
		root := filepath.Join(c.Dir, sub)
		if _, err := os.Stat(root); err != nil {
			root = c.Dir
		}
		found, err := findFirst(root, match)
		if err != nil {
			return err
		}
		if found == "" {
			return fmt.Errorf("no %s under %s", what, c.Dir)
		}
		*dst = found
		return nil
	}
	if err := find(&p.Core, "c_api", coreName(), func(name string, isDir bool) bool {
		return !isDir && name == coreName()
	}); err != nil {
		return Paths{}, err
	}
	if err := find(&p.ONNXRuntime, "onnxruntime", "voicevox_onnxruntime library", func(name string, isDir bool) bool {
		return !isDir && isONNXRuntime(name)
	}); err != nil {
		return Paths{}, err
	}
	if err := find(&p.Dict, "dict", "Open JTalk dictionary (open_jtalk_dic_utf_8-*)", func(name string, isDir bool) bool {
		return isDir && strings.HasPrefix(name, "open_jtalk_dic_utf_8-")
	}); err != nil {
		return Paths{}, err
	}
	if p.Models == "" {
		for _, sub := range []string{filepath.Join("models", "vvms"), "models"} {
			dir := filepath.Join(c.Dir, sub)
			if hasVVM(dir) {
				p.Models = dir
				break
			}
		}
		if p.Models == "" {
			return Paths{}, fmt.Errorf("no voice models (*.vvm) under %s", filepath.Join(c.Dir, "models"))
		}
	}
	return p, nil
}

func coreName() string {
	switch runtime.GOOS {
	case "windows":
		return "voicevox_core.dll"
	case "darwin":
		return "libvoicevox_core.dylib"
	default:
		return "libvoicevox_core.so"
	}
}

// Linux has a version after ".so" (libvoicevox_onnxruntime.so.1.17.3),
// macOS before ".dylib".
func isONNXRuntime(name string) bool {
	switch runtime.GOOS {
	case "windows":
		return strings.EqualFold(name, "voicevox_onnxruntime.dll")
	case "darwin":
		return strings.HasPrefix(name, "libvoicevox_onnxruntime") && strings.HasSuffix(name, ".dylib")
	default:
		return strings.HasPrefix(name, "libvoicevox_onnxruntime.so")
	}
}

// findFirst walks root breadth-first so that the shallowest match wins.
func findFirst(root string, match func(name string, isDir bool) bool) (string, error) {
	level := []string{root}
	for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
		var next []string
		for _, dir := range level {
			entries, err := os.ReadDir(dir)
			if err != nil {
				if errors.Is(err, fs.ErrPermission) {
					continue
				}
				return "", err
			}
			for _, e := range entries {
				path := filepath.Join(dir, e.Name())
				if match(e.Name(), e.IsDir()) {
					return path, nil
				}
				if e.IsDir() {
					next = append(next, path)
				}
			}
		}
		level = next
	}
	return "", nil
}

func hasVVM(dir string) bool {
	matches, _ := filepath.Glob(filepath.Join(dir, "*.vvm"))
	return len(matches) > 0
}
