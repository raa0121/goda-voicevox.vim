package voicevox

import "testing"

func TestCast(t *testing.T) {
	styles := []Style{
		{ID: 1, Speaker: "ずんだもん", Style: "あまあま"},
		{ID: 2, Speaker: "四国めたん", Style: "ノーマル"},
		{ID: 3, Speaker: "ずんだもん", Style: "ノーマル"},
		{ID: 4, Speaker: "春日部つむぎ", Style: "ささやき"},
		{ID: 5, Speaker: "春日部つむぎ", Style: "ヒソヒソ"},
	}
	c := NewCast(styles)
	for line, want := range map[string]struct {
		id    uint32
		words string
	}{
		"ずんだもん「こんにちは」":        {3, "こんにちは"},
		"ずんだもん（あまあま）「あまいのだ」":  {1, "あまいのだ"},
		"ずんだもん(あまあま) 「半角でも」":  {1, "半角でも"},
		"  四国めたん「閉じ括弧なし":      {2, "閉じ括弧なし"},
		"春日部つむぎ「ノーマルがなければ最初」": {4, "ノーマルがなければ最初"},
		"四国めたん「「入れ子」もそのまま」":   {2, "「入れ子」もそのまま"},
	} {
		s, words, ok := c.Parse(line)
		if !ok || s.ID != want.id || words != want.words {
			t.Errorf("Parse(%q) = %d %q %v, want %d %q", line, s.ID, words, ok, want.id, want.words)
		}
	}
	for _, line := range []string{"誰か「こんにちは」", "「かぎ括弧だけ」", "ずんだもんは「なのだ」と言った", "普通の文"} {
		if _, _, ok := c.Parse(line); ok {
			t.Errorf("Parse(%q) found a speaker", line)
		}
	}
}

func TestTextsOfScript(t *testing.T) {
	zunda := Style{ID: 3, Speaker: "ずんだもん", Style: "ノーマル"}
	def := Style{ID: 2, Speaker: "四国めたん", Style: "ノーマル"}
	cast := NewCast([]Style{zunda, def})
	dict := newDictionary(map[string]string{"ずんだもん": "ずんだ", "vim": "ヴィム"})
	got := Texts([]string{"ずんだもん「Vimなのだ」", "地の文のずんだもん"}, dict, cast, def)
	want := []Text{{Index: 0, Text: "ヴィムなのだ", Style: zunda}, {Index: 1, Text: "地の文のずんだ", Style: def}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("texts = %v, want %v", got, want)
	}
}
