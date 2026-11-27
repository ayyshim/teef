package artifacts

import (
	"fmt"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// ComputeUnifiedDiff generates line-level diff entries comparing oldText to newText.
func ComputeUnifiedDiff(oldText, newText string) []domain.DiffLine {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)

	// LCS dynamic programming table (kept bounded for huge files)
	m, n := len(oldLines), len(newLines)
	if m*n > 2_000_000 {
		return simpleFallbackDiff(oldLines, newLines)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var out []domain.DiffLine
	i, j, lineNo, seq := 0, 0, 1, 1
	for i < m && j < n {
		if oldLines[i] == newLines[j] {
			out = append(out, domain.DiffLine{
				ID:         fmt.Sprintf("dl-%d", seq),
				Type:       "context",
				LineNumber: lineNo,
				Content:    newLines[j],
			})
			i++
			j++
			lineNo++
			seq++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out = append(out, domain.DiffLine{
				ID:         fmt.Sprintf("dl-%d", seq),
				Type:       "remove",
				LineNumber: lineNo,
				Content:    oldLines[i],
			})
			i++
			seq++
		} else {
			out = append(out, domain.DiffLine{
				ID:         fmt.Sprintf("dl-%d", seq),
				Type:       "add",
				LineNumber: lineNo,
				Content:    newLines[j],
			})
			j++
			lineNo++
			seq++
		}
	}
	for i < m {
		out = append(out, domain.DiffLine{
			ID:         fmt.Sprintf("dl-%d", seq),
			Type:       "remove",
			LineNumber: lineNo,
			Content:    oldLines[i],
		})
		i++
		seq++
	}
	for j < n {
		out = append(out, domain.DiffLine{
			ID:         fmt.Sprintf("dl-%d", seq),
			Type:       "add",
			LineNumber: lineNo,
			Content:    newLines[j],
		})
		j++
		lineNo++
		seq++
	}

	return trimContextWindow(out, 3)
}

func simpleFallbackDiff(oldLines, newLines []string) []domain.DiffLine {
	var out []domain.DiffLine
	seq := 1
	for i, l := range oldLines {
		out = append(out, domain.DiffLine{ID: fmt.Sprintf("dl-%d", seq), Type: "remove", LineNumber: i + 1, Content: l})
		seq++
	}
	for i, l := range newLines {
		out = append(out, domain.DiffLine{ID: fmt.Sprintf("dl-%d", seq), Type: "add", LineNumber: i + 1, Content: l})
		seq++
	}
	return out
}

func trimContextWindow(lines []domain.DiffLine, radius int) []domain.DiffLine {
	keep := make([]bool, len(lines))
	anyChange := false
	for i, l := range lines {
		if l.Type != "context" {
			anyChange = true
			start := max(0, i-radius)
			end := min(len(lines)-1, i+radius)
			for k := start; k <= end; k++ {
				keep[k] = true
			}
		}
	}
	if !anyChange {
		return nil
	}
	var out []domain.DiffLine
	for i, l := range lines {
		if keep[i] {
			out = append(out, l)
		}
	}
	return out
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// RenderClean produces the accepted document content (excluding removed lines).
func RenderClean(lines []domain.DiffLine) string {
	var b strings.Builder
	for _, l := range lines {
		if l.Type == "remove" {
			continue
		}
		b.WriteString(l.Content)
		b.WriteByte('\n')
	}
	return b.String()
}

// RenderRedline produces a unified tracked redline text file.
func RenderRedline(filePath string, lines []domain.DiffLine) string {
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", filePath, filePath)
	for _, l := range lines {
		prefix := " "
		if l.Type == "add" {
			prefix = "+"
		} else if l.Type == "remove" {
			prefix = "-"
		}
		fmt.Fprintf(&b, "%s%s\n", prefix, l.Content)
	}
	return b.String()
}
