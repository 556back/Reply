package knowledgelex

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Term struct {
	Text       string
	Identifier bool
}

var punctuation = strings.NewReplacer("‐", "-", "‑", "-", "‒", "-", "–", "-", "—", "-", "−", "-")

func Normalize(text string) string {
	return punctuation.Replace(cases.Fold().String(norm.NFKC.String(text)))
}

// Terms uses overlapping bigrams for Chinese text and keeps punctuation inside identifiers.
func Terms(text string) []Term {
	runes := []rune(Normalize(text))
	var out []Term
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.Is(unicode.Han, r):
			end := i + 1
			if end < len(runes) && unicode.Is(unicode.Han, runes[end]) {
				end++
			}
			// Singles support short queries while normal Chinese queries use bigrams.
			out = append(out, Term{Text: string(runes[i : i+1])})
			if end > i+1 {
				out = append(out, Term{Text: string(runes[i:end])})
			}
			i++
		case wordRune(r):
			end := i + 1
			for end < len(runes) {
				next := runes[end]
				if !wordRune(next) && !(strings.ContainsRune("-_.:/", next) &&
					end+1 < len(runes) && wordRune(runes[end+1])) {
					break
				}
				end++
			}
			addWord(&out, runes[i:end])
			i = end
		default:
			i++
		}
	}
	return out
}

func wordRune(r rune) bool {
	return !unicode.Is(unicode.Han, r) && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func addWord(out *[]Term, word []rune) {
	var letters, digits, separators bool
	for _, r := range word {
		letters = letters || unicode.IsLetter(r)
		digits = digits || unicode.IsDigit(r)
		separators = separators || strings.ContainsRune("-_.:/", r)
	}
	if digits && (letters || separators) {
		*out = append(*out, Term{Text: string(word), Identifier: true})
		return
	}
	for _, part := range strings.FieldsFunc(string(word), func(r rune) bool { return !wordRune(r) }) {
		*out = append(*out, Term{Text: part})
	}
}

func Key(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

// IsQueryTerm filters conversational filler and the single Han characters
// emitted alongside bigrams. A one-character query is handled by the caller.
func IsQueryTerm(term Term) bool {
	switch term.Text {
	case "你好", "您好", "请问", "如何", "怎么", "什么", "能否", "是否", "一下", "谢谢", "可以",
		"the", "a", "an", "is", "do", "does", "to", "for", "how", "what", "can", "i", "my", "please", "help", "me":
		return false
	}
	for _, r := range term.Text {
		return !unicode.Is(unicode.Han, r) || len([]rune(term.Text)) > 1
	}
	return false
}
