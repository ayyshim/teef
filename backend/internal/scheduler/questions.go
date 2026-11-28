package scheduler

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// reQuestionLine finds a line that asks the Operator something: `QUESTION:` or
// `CLARIFICATION NEEDED:`, also when bold, quoted or bulleted.
var reQuestionLine = regexp.MustCompile(`(?im)^[ \t>*_-]*(?:\*\*)?(?:QUESTION|CLARIFICATION NEEDED)(?:\*\*)?[ \t]*:(?:\*\*)?[ \t]*`)

// pendingQuestion returns the question a run ended on: the text from its first question line
// to the end of the result, without the prefix. It is empty when the run asked nothing.
func pendingQuestion(summary string) string {
	loc := reQuestionLine.FindStringIndex(summary)
	if loc == nil {
		return ""
	}
	return cut(strings.TrimSpace(summary[loc[1]:]), 1500)
}

// questionTitle is the question's first line, short enough for an Inbox title.
func questionTitle(q string) string {
	line, _, _ := strings.Cut(q, "\n")
	line = cut(strings.TrimSpace(strings.Trim(line, "*_ ")), 140)
	if line == "" {
		return "Question for the Operator"
	}
	return line
}

// capSummary keeps a stored result summary to the pod's limit.
func capSummary(s string) string {
	return cut(strings.TrimSpace(s), 4000)
}

// cut shortens s to at most n bytes on a rune boundary, marking the cut with an ellipsis.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
