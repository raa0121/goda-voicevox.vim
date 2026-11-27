package voicevox

import (
	"regexp"
	"strings"
	"unicode"
)

// The modes of Shape: how the lines are made fit to be read.
const (
	// ModePlain reads the lines as they are.
	ModePlain = "plain"
	// ModeMarkdown leaves out the marks of Markdown, URLs and code blocks.
	ModeMarkdown = "markdown"
	// ModeComment takes the lines as the comments of code, which the editor
	// has taken out of it, and leaves out their comment marks and URLs. The
	// comments of a line are split by CommentSep.
	ModeComment = "comment"
)

// CommentSep splits the comments of a line in ModeComment: their marks are
// at the ends of each ("/* a */ // b").
const CommentSep = "\x1f"

// Shape returns the lines made fit to be read in mode, one for each line:
// a line with nothing to read is empty. first is the number of the first
// line in its buffer, or 0 when it is not known: a front matter is only
// found at the top of a buffer.
func Shape(lines []string, mode string, first int) []string {
	switch mode {
	case ModeMarkdown:
		return shapeMarkdown(lines, first == 1)
	case ModeComment:
		out := make([]string, len(lines))
		for i, l := range lines {
			parts := strings.Split(l, CommentSep)
			for j, c := range parts {
				parts[j] = strings.TrimSpace(readable(stripURLs(stripCommentMarks(c))))
			}
			out[i] = strings.TrimSpace(strings.Join(parts, " "))
		}
		return out
	default:
		return lines
	}
}

var (
	reURL = regexp.MustCompile(`<?\b(?:https?|ftp|file)://[^\s<>]+>?`)

	reCommentStart = regexp.MustCompile(`^\s*(?:<!--|/\*+!?|//+!?|\(\*|\{-|#+!?|--+|;+|%+|"|\*+(?:\s|$))\s*`)
	reCommentEnd   = regexp.MustCompile(`\s*(?:\*+/|-->|\*\)|-\})\s*$`)

	reFence      = regexp.MustCompile("^\\s{0,3}(`{3,}|~{3,})")
	reHeading    = regexp.MustCompile(`^\s{0,3}#{1,6}(?:\s+|$)`)
	reHeadingEnd = regexp.MustCompile(`\s+#+\s*$`)
	reQuote      = regexp.MustCompile(`^\s*(?:>\s?)+`)
	reListItem   = regexp.MustCompile(`^\s*(?:[-*+]|\d{1,9}[.)])\s+(?:\[[ xX]\]\s+)?`)
	reRule       = regexp.MustCompile(`^\s{0,3}(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	reTableSep   = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
	reRefDef     = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s*\S+`)
	reImage      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	reLink       = regexp.MustCompile(`\[([^\]]+)\](?:\([^)]*\)|\[[^\]]*\])`)
	reFootnote   = regexp.MustCompile(`\[\^[^\]]+\]`)
	reHTMLTag    = regexp.MustCompile(`</?[A-Za-z][^>]*>|<!--.*?-->`)
	reCode       = regexp.MustCompile("`+([^`]*)`+")
	reStrong     = regexp.MustCompile(`\*{1,3}|~~`)
	// "_" marks emphasis only next to a character not of a word, so that
	// snake_case is left as it is.
	reUnderscore = regexp.MustCompile(`(^|[^\pL\pN_])_{1,3}([^_]+?)_{1,3}([^\pL\pN_]|$)`)
	reEscape     = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!|>~])")
)

// An escaped mark is kept out of the way of the rules as a character of the
// Private Use Area, offset from escapeBase by the mark.
const escapeBase = 0xF0000

func stripCommentMarks(s string) string {
	return reCommentEnd.ReplaceAllString(reCommentStart.ReplaceAllString(s, ""), "")
}

func stripURLs(s string) string { return reURL.ReplaceAllString(s, "") }

// readable is s, or "" when s has no letter or digit: a line of marks
// alone ("-----", "*/") is not read.
func readable(s string) string {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return s
		}
	}
	return ""
}

func shapeMarkdown(lines []string, top bool) []string {
	out := make([]string, len(lines))
	start := 0
	if top && len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
				start = i + 1
				break
			}
		}
	}
	var fence string
	for i := start; i < len(lines); i++ {
		l := lines[i]
		if fence != "" {
			if m := reFence.FindStringSubmatch(l); m != nil && m[1][0] == fence[0] && len(m[1]) >= len(fence) {
				fence = ""
			}
			continue
		}
		if m := reFence.FindStringSubmatch(l); m != nil {
			fence = m[1]
			continue
		}
		out[i] = readable(markdownLine(l))
	}
	return out
}

func markdownLine(l string) string {
	if reRule.MatchString(l) || reTableSep.MatchString(l) || reRefDef.MatchString(l) {
		return ""
	}
	l = reEscape.ReplaceAllStringFunc(l, func(m string) string {
		return string(rune(escapeBase + int(m[1])))
	})
	if reHeading.MatchString(l) {
		l = reHeadingEnd.ReplaceAllString(reHeading.ReplaceAllString(l, ""), "")
	}
	l = reQuote.ReplaceAllString(l, "")
	l = reListItem.ReplaceAllString(l, "")
	l = reImage.ReplaceAllString(l, "$1")
	l = reLink.ReplaceAllString(l, "$1")
	l = reFootnote.ReplaceAllString(l, "")
	l = stripURLs(l)
	l = reHTMLTag.ReplaceAllString(l, "")
	l = reCode.ReplaceAllString(l, "$1")
	l = reStrong.ReplaceAllString(l, "")
	l = reUnderscore.ReplaceAllString(l, "$1$2$3")
	if strings.Contains(l, "|") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(l), "|"), "|")
		for i, c := range cells {
			cells[i] = strings.TrimSpace(c)
		}
		l = strings.Join(cells, "、")
	}
	return strings.Map(func(r rune) rune {
		if escapeBase < r && r < escapeBase+0x80 {
			return r - escapeBase
		}
		return r
	}, l)
}
