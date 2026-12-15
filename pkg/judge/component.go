package judge

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const QueueCPP = "cpp-queue-v1"

// ValidateComponent checks the exercise contract only. All code still runs
// under the ordinary compiler and execution sandbox limits.
func ValidateComponent(mode string, forbidIncludes bool, language, source string) error {
	if mode == "" && !forbidIncludes {
		return nil
	}
	if mode != QueueCPP || language != "CPP" || !utf8.ValidString(source) || strings.TrimSpace(source) == "" || strings.ContainsRune(source, 0) {
		return errors.New("expected a C++ queue component")
	}
	// The restricted variant disallows every preprocessing directive, including
	// the alternative spelling for #. This is a lexical rule, even in comments.
	if forbidIncludes && (strings.Contains(source, "#") || strings.Contains(strings.ReplaceAll(strings.ReplaceAll(source, "\\\r\n", ""), "\\\n", ""), "%:")) {
		return errors.New("preprocessor markers are forbidden in this exercise")
	}
	return nil
}
