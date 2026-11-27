//go:build !windows

package voicevox

import "github.com/ebitengine/purego"

func preload(path string) error {
	_, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err
}
