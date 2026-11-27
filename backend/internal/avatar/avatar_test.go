package avatar

import (
	"strings"
	"testing"
)

func TestRingsAvatarDeterministic(t *testing.T) {
	svg1, err := RingsSVG("Atlas")
	if err != nil {
		t.Fatalf("RingsSVG: %v", err)
	}
	if !strings.Contains(svg1, "<svg") || !strings.Contains(svg1, "</svg>") {
		t.Fatalf("expected valid SVG output, got: %q", svg1[:min(len(svg1), 80)])
	}
	svg2, err := RingsSVG("Atlas")
	if err != nil {
		t.Fatalf("RingsSVG second call: %v", err)
	}
	if svg1 != svg2 {
		t.Fatalf("expected deterministic SVG for same seed")
	}

	uri := RingsDataURI("Atlas")
	if !strings.HasPrefix(uri, "data:image/svg+xml") {
		t.Fatalf("expected SVG data URI, got: %q", uri[:min(len(uri), 40)])
	}
}
