package voicevox

import (
	"regexp"
	"strings"
)

// Cast finds the speaker of a line of a script: ずんだもん「こんにちは」 is
// read by ずんだもん, ずんだもん（あまあま）「…」 by that style of hers.
type Cast map[string]Style

// NewCast knows the speakers of styles by their labels and by their names.
// A name alone is the style "ノーマル", or the first by ID when there is
// none.
func NewCast(styles []Style) Cast {
	c := Cast{}
	for _, s := range styles {
		c[s.Label()] = s
		if cur, ok := c[s.Speaker]; !ok || s.Style == "ノーマル" && cur.Style != "ノーマル" {
			c[s.Speaker] = s
		}
	}
	return c
}

// normalizeName lets a label be written with half-width parentheses.
func normalizeName(name string) string {
	return strings.NewReplacer("(", "（", ")", "）").Replace(name)
}

var reLine = regexp.MustCompile(`^\s*([^「」\s]+?)\s*「(.*)$`)

// Parse returns the style and the words of a line of the script. ok is
// false when the line has no speaker of c: it is read as it is.
func (c Cast) Parse(line string) (s Style, words string, ok bool) {
	m := reLine.FindStringSubmatch(line)
	if m == nil {
		return Style{}, "", false
	}
	s, ok = c[normalizeName(m[1])]
	if !ok {
		return Style{}, "", false
	}
	return s, strings.TrimSuffix(strings.TrimSpace(m[2]), "」"), true
}
