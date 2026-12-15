package assistant

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MinQuestionRunes = 3
	MaxQuestionRunes = 500
)

var ErrInvalidQuestion = errors.New("assistant: invalid question")

// NormalizeQuestion enforces the input limits and collapses whitespace.
func NormalizeQuestion(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ErrInvalidQuestion
	}
	var b strings.Builder
	space := false
	for _, r := range raw {
		switch {
		case unicode.IsSpace(r):
			space = b.Len() > 0
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return "", ErrInvalidQuestion
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	question := b.String()
	if n := utf8.RuneCountInString(question); n < MinQuestionRunes || n > MaxQuestionRunes {
		return "", ErrInvalidQuestion
	}
	return question, nil
}

// fold lowercases and strips diacritics so Vietnamese with or without tone
// marks compares equal.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteByte('d')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var solutionRequests = []*regexp.Regexp{
	regexp.MustCompile(`\b(full|complete|whole|final|accepted|ac|working|ready|copy paste)\s+(solution|code|answer|implementation)s?\b`),
	regexp.MustCompile(`\b(solution|answer|answers)\s+(to|for|of)\b`),
	regexp.MustCompile(`\b(give|show|tell|send|write|provide|post|paste|need|want|get)\b.{0,25}\b(solution|answer|code)\b.{0,40}\b(problem|exercise|challenge|task|homework|assignment|leetcode|codeforces|contest|question)\b`),
	regexp.MustCompile(`\b(problem|exercise|challenge|task|homework|assignment|leetcode|codeforces|contest|question)\b.{0,40}\b(solution|answer|code)\b`),
	regexp.MustCompile(`\bsolve\s+(this|it|that|the)\b`),
	regexp.MustCompile(`\b(do|finish|complete)\s+(my|this|the)\s+(homework|assignment|problem|exercise)\b`),
	regexp.MustCompile(`\b(loi giai|dap an|code mau|giai (giup|ho|dum|bai)|lam (giup|ho|dum) (minh |em |toi )?bai)\b`),
	regexp.MustCompile(`\b(viet|cho|gui|dua)( minh| em| toi)?\b.{0,15}\b(code|loi giai|dap an)\b`),
}

// SeeksSolution reports whether the question asks for a worked solution or
// complete code for a practice problem rather than for an explanation.
func SeeksSolution(question string) bool {
	folded := fold(question)
	for _, re := range solutionRequests {
		if re.MatchString(folded) {
			return true
		}
	}
	return false
}

var (
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	webAddress   = regexp.MustCompile(`(?i)\bhttps?://\S+`)
)

// redact keeps obvious personal identifiers and link destinations out of
// provider prompts.
func redact(s string) string {
	return webAddress.ReplaceAllString(emailAddress.ReplaceAllString(s, "[email]"), "[link]")
}
