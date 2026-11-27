package voicevox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDictionaryReplace(t *testing.T) {
	d := newDictionary(map[string]string{
		"vim":        "ヴィム",
		"neovim":     "ネオヴィム",
		"typescript": "タイプスクリプト",
		"type":       "タイプ",
		"c++":        "シープラスプラス",
		"東京都":        "トーキョート",
	})
	for in, want := range map[string]string{
		"Vimで書く":            "ヴィムで書く",
		"VIM と vim":         "ヴィム と ヴィム",
		"Neovim":            "ネオヴィム",
		"TypeScript の type": "タイプスクリプト の タイプ",
		"Vimrc と gvim":      "Vimrc と gvim",
		"vim_foo":           "vim_foo",
		"C++で":              "シープラスプラスで",
		"東京都庁":              "トーキョート庁",
		"(vim)":             "(ヴィム)",
	} {
		if got := d.Replace(in); got != want {
			t.Errorf("Replace(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEmptyDictionary(t *testing.T) {
	var nilDict *Dictionary
	for _, d := range []*Dictionary{nilDict, newDictionary(nil)} {
		if got := d.Replace("Vim"); got != "Vim" {
			t.Errorf("Replace = %q", got)
		}
	}
}

func TestLoadDictionary(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.tsv")
	b := filepath.Join(dir, "b.tsv")
	os.WriteFile(a, []byte("\ufeff# comment\r\nVim\tヴィム\r\n\r\ngoda\tゴダ\r\nVisual Studio Code\tブイエスコード\n"), 0o644)
	os.WriteFile(b, []byte("GODA\tゴーダ\n"), 0o644)
	d, err := LoadDictionary([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.Replace("Vim と goda と Visual Studio Code"), "ヴィム と ゴーダ と ブイエスコード"; got != want {
		t.Errorf("Replace = %q, want %q", got, want)
	}
}

func TestLoadDictionaryErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.tsv")
	os.WriteFile(bad, []byte("Vim\tヴィム\nno tab\n"), 0o644)
	if _, err := LoadDictionary([]string{bad}); err == nil || !strings.Contains(err.Error(), "bad.tsv:2") {
		t.Errorf("bad line: %v", err)
	}
	if _, err := LoadDictionary([]string{filepath.Join(dir, "none.tsv")}); err == nil {
		t.Error("no file: no error")
	}
}
