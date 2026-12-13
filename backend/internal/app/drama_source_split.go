package app

import (
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/production"
)

// splitDramaSourceText 只切分取材范围，保留换行、标点和对话的闭引号。
func splitDramaSourceText(text string) []string {
	const window = production.ScriptSourceChapterRunes
	if utf8.RuneCountInString(text) <= window {
		return []string{text}
	}
	var parts []string
	runes := []rune(text)
	for len(runes) > window {
		end := window
		paragraph, sentence := 0, 0
		for i, ch := range runes[:window] {
			if ch == '\n' {
				paragraph = i + 1
			}
			if strings.ContainsRune("。！？!?…", ch) || (sentence == i && i > 0 && strings.ContainsRune("”’」』）\"", ch)) {
				sentence = i + 1
			}
		}
		if paragraph >= window/2 {
			end = paragraph
		} else if sentence >= window/2 {
			end = sentence
		}
		if part := string(runes[:end]); strings.TrimSpace(part) != "" {
			parts = append(parts, part)
		}
		runes = runes[end:]
	}
	if tail := string(runes); strings.TrimSpace(tail) != "" {
		parts = append(parts, tail)
	}
	return parts
}
