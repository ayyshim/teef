package artifacts

import (
	"strings"
	"testing"
)

func TestComputeUnifiedDiffAndRenders(t *testing.T) {
	oldDoc := "line one\nold line\nline three\n"
	newDoc := "line one\nnew line\nextra line\nline three\n"

	lines := ComputeUnifiedDiff(oldDoc, newDoc)
	if len(lines) == 0 {
		t.Fatal("expected non-empty diff")
	}

	clean := RenderClean(lines)
	if strings.Contains(clean, "old line") || !strings.Contains(clean, "new line") || !strings.Contains(clean, "extra line") {
		t.Fatalf("unexpected clean render:\n%s", clean)
	}

	redline := RenderRedline("brief.md", lines)
	if !strings.Contains(redline, "-old line") || !strings.Contains(redline, "+new line") {
		t.Fatalf("unexpected redline render:\n%s", redline)
	}
}
