package voicevox

import "golang.org/x/sys/windows"

func preload(path string) error {
	_, err := windows.LoadDLL(path)
	return err
}
