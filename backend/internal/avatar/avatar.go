package avatar

import (
	"fmt"
	"strings"
	"sync"

	dicebear "github.com/dicebear/dicebear-go/v10"
	"github.com/dicebear/styles/v10"
)

var (
	ringsOnce  sync.Once
	ringsStyle *dicebear.Style
	ringsErr   error
)

func loadRingsStyle() (*dicebear.Style, error) {
	ringsOnce.Do(func() {
		ringsStyle, ringsErr = dicebear.NewStyle([]byte(styles.Rings))
	})
	return ringsStyle, ringsErr
}

func normalizeSeed(seed string) string {
	s := strings.TrimSpace(seed)
	if s == "" {
		return "teef-member"
	}
	return s
}

// RingsSVG generates a deterministic DiceBear "rings" SVG for the given seed.
func RingsSVG(seed string) (string, error) {
	style, err := loadRingsStyle()
	if err != nil {
		return "", fmt.Errorf("load dicebear rings style: %w", err)
	}
	av, err := dicebear.NewAvatar(style, map[string]any{
		"seed": normalizeSeed(seed),
		"size": 96,
	})
	if err != nil {
		return "", fmt.Errorf("generate dicebear rings avatar: %w", err)
	}
	return av.SVG(), nil
}

// RingsDataURI generates a deterministic DiceBear "rings" data URI for the given seed.
func RingsDataURI(seed string) string {
	style, err := loadRingsStyle()
	if err != nil {
		return ""
	}
	av, err := dicebear.NewAvatar(style, map[string]any{
		"seed": normalizeSeed(seed),
		"size": 96,
	})
	if err != nil {
		return ""
	}
	return av.DataURI()
}
