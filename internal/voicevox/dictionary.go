package voicevox

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Dictionary replaces words with their readings before the text is read:
// Open JTalk reads a word it does not know, such as most English words,
// letter by letter.
//
// A word is matched whatever its case. A word that begins or ends with a
// letter, digit or "_" of ASCII is matched only where it is not next to
// another such character, so that "vim" is not found in "Neovim"; a
// Japanese character next to it is no obstacle ("Vimで"). The longest word
// is taken where several match.
type Dictionary struct {
	re       *regexp.Regexp
	readings map[string]string
}

// LoadDictionary reads the files in turn; a word of a later file replaces
// the same word of an earlier one. No files make an empty Dictionary.
//
// A file has a word and its reading on each line, split by a tab. Empty
// lines and lines that begin with "#" are skipped.
func LoadDictionary(files []string) (*Dictionary, error) {
	readings := map[string]string{}
	for _, f := range files {
		if err := readDictionary(f, readings); err != nil {
			return nil, err
		}
	}
	return newDictionary(readings), nil
}

func readDictionary(path string, readings map[string]string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("dictionary: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if n == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		word, reading, ok := strings.Cut(line, "\t")
		word, reading = strings.TrimSpace(word), strings.TrimSpace(reading)
		if !ok || word == "" {
			return fmt.Errorf("dictionary: %s:%d: want a word and its reading split by a tab", path, n)
		}
		readings[strings.ToLower(word)] = reading
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("dictionary: %s: %w", path, err)
	}
	return nil
}

func newDictionary(readings map[string]string) *Dictionary {
	if len(readings) == 0 {
		return &Dictionary{}
	}
	words := make([]string, 0, len(readings))
	for w := range readings {
		words = append(words, w)
	}
	// Go's regexp takes the first alternative that matches, not the
	// longest.
	sort.Slice(words, func(i, j int) bool {
		if li, lj := utf8.RuneCountInString(words[i]), utf8.RuneCountInString(words[j]); li != lj {
			return li > lj
		}
		return words[i] < words[j]
	})
	alts := make([]string, len(words))
	for i, w := range words {
		alt := regexp.QuoteMeta(w)
		if first, _ := utf8.DecodeRuneInString(w); isASCIIWord(first) {
			alt = `\b` + alt
		}
		if last, _ := utf8.DecodeLastRuneInString(w); isASCIIWord(last) {
			alt += `\b`
		}
		alts[i] = alt
	}
	return &Dictionary{
		re:       regexp.MustCompile(`(?i)(?:` + strings.Join(alts, "|") + `)`),
		readings: readings,
	}
}

// isASCIIWord is what \b of Go's regexp takes as a character of a word.
func isASCIIWord(r rune) bool {
	return r == '_' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// Replace returns text with the words replaced by their readings.
func (d *Dictionary) Replace(text string) string {
	if d == nil || d.re == nil {
		return text
	}
	return d.re.ReplaceAllStringFunc(text, func(m string) string {
		// (?i) folds a few characters that ToLower does not, such as "ſ"
		// with "s": they are left as they are.
		if r, ok := d.readings[strings.ToLower(m)]; ok {
			return r
		}
		return m
	})
}
