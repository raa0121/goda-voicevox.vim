package voicevox

import (
	"strings"
	"testing"
)

func TestShapeMarkdown(t *testing.T) {
	in := []string{
		"---",
		"title: Hello",
		"---",
		"# 見出し #",
		"本文は **太字** と *斜体* と ~~取り消し~~ と `code` です。",
		"[リンク](https://example.com) と ![画像](a.png) と <https://example.com> と https://example.com/a?b=c",
		"- 項目",
		"1. 番号",
		"- [x] 済み",
		"> 引用",
		"```go",
		"fmt.Println(\"読まない\")",
		"```",
		"| 名前 | 値 |",
		"|------|---:|",
		"| a | 1 |",
		"***",
		"[ref]: https://example.com",
		"snake_case と _強調_ と \\*星\\*",
		"注釈[^1]<br>改行",
		"",
		"~~~",
		"~~~ではない",
	}
	want := []string{
		"", "", "",
		"見出し",
		"本文は 太字 と 斜体 と 取り消し と code です。",
		"リンク と 画像 と  と ",
		"項目",
		"番号",
		"済み",
		"引用",
		"", "", "",
		"名前、値",
		"",
		"a、1",
		"",
		"",
		"snake_case と 強調 と *星*",
		"注釈改行",
		"",
		"", "",
	}
	got := Shape(in, ModeMarkdown, 1)
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d %q: got %q, want %q", i+1, in[i], got[i], want[i])
		}
	}
}

// Away from the top of the buffer, "---" is a rule, not a front matter.
func TestShapeMarkdownNotTop(t *testing.T) {
	got := Shape([]string{"---", "本文", "---"}, ModeMarkdown, 5)
	if strings.Join(got, "|") != "|本文|" {
		t.Errorf("got %q", got)
	}
}

func TestShapeComment(t *testing.T) {
	for in, want := range map[string]string{
		"// 行のコメント":            "行のコメント",
		"/// ドキュメント":           "ドキュメント",
		"/* ブロック */":           "ブロック",
		"/**":                  "",
		" * 続きの行":              "続きの行",
		" */":                  "",
		"# Python のコメント":       "Python のコメント",
		"-- Lua のコメント":         "Lua のコメント",
		"\" Vim のコメント":         "Vim のコメント",
		"<!-- HTML -->":        "HTML",
		"// see https://a.b/c": "see",
		"// ---------":         "",
		"/* 中 */\x1f// 末尾":     "中 末尾",
		"/* a */\x1f/* ** */":  "a",
		"":                     "",
	} {
		if got := Shape([]string{in}, ModeComment, 0)[0]; got != want {
			t.Errorf("Shape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShapePlain(t *testing.T) {
	in := []string{"# そのまま", "**読む**"}
	if got := Shape(in, ModePlain, 1); strings.Join(got, "|") != strings.Join(in, "|") {
		t.Errorf("got %q", got)
	}
}
