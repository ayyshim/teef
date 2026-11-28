package daemon

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func imageSandbox(t *testing.T) (root, outside string, sb *Sandbox) {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(tmp, "shared")
	outside = filepath.Join(tmp, "secret")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sb, err = NewSandbox([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	return root, outside, sb
}

func TestReadImageHappyPath(t *testing.T) {
	root, _, sb := imageSandbox(t)
	want := pngBytes(t)
	p := filepath.Join(root, "shot.PNG")
	if err := os.WriteFile(p, want, 0o644); err != nil {
		t.Fatal(err)
	}
	res := ReadImage(sb, protocol.ReadImageReqPayload{Path: p})
	if res.Code != "" || res.Error != "" {
		t.Fatalf("unexpected failure: %+v", res)
	}
	if res.MimeType != "image/png" || res.Size != int64(len(want)) || !bytes.Equal(res.Data, want) || res.ModTime == 0 {
		t.Fatalf("bad response: mime=%q size=%d data=%d", res.MimeType, res.Size, len(res.Data))
	}
}

func TestReadImageChunks(t *testing.T) {
	root, _, sb := imageSandbox(t)
	want := pngBytes(t)
	p := filepath.Join(root, "a.png")
	_ = os.WriteFile(p, want, 0o644)
	var got []byte
	for off := int64(0); off < int64(len(want)); {
		res := ReadImage(sb, protocol.ReadImageReqPayload{Path: p, Offset: off, Length: 10})
		if res.Code != "" || len(res.Data) == 0 || len(res.Data) > 10 {
			t.Fatalf("offset %d: %+v", off, res)
		}
		got = append(got, res.Data...)
		off += int64(len(res.Data))
	}
	if !bytes.Equal(got, want) {
		t.Fatal("reassembled chunks differ")
	}
}

func TestReadImageRejects(t *testing.T) {
	root, outside, sb := imageSandbox(t)
	data := pngBytes(t)
	_ = os.WriteFile(filepath.Join(outside, "secret.png"), data, 0o644)
	_ = os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hi"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fake.png"), []byte("just some text, not an image"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "vector.svg"), []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "big.png"), append(append([]byte{}, data...), make([]byte, MaxImageBytes)...), 0o644)
	if err := os.Mkdir(filepath.Join(root, "dir.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png")); err != nil {
		t.Fatal(err)
	}
	// A sibling directory sharing the root's name prefix must not pass the prefix check.
	sibling := root + "-evil"
	_ = os.MkdirAll(sibling, 0o755)
	_ = os.WriteFile(filepath.Join(sibling, "x.png"), data, 0o644)

	tests := []struct {
		name, path, code string
	}{
		{"traversal", filepath.Join(root, "..", "secret", "secret.png"), ImageForbidden},
		{"absolute outside", filepath.Join(outside, "secret.png"), ImageForbidden},
		{"symlink escape", filepath.Join(root, "link.png"), ImageForbidden},
		{"prefix sibling", filepath.Join(sibling, "x.png"), ImageForbidden},
		{"empty", "", ImageForbidden},
		{"nul byte", filepath.Join(root, "a\x00.png"), ImageForbidden},
		{"non image ext", filepath.Join(root, "notes.txt"), ImageUnsupported},
		{"svg", filepath.Join(root, "vector.svg"), ImageUnsupported},
		{"text renamed png", filepath.Join(root, "fake.png"), ImageUnsupported},
		{"directory", filepath.Join(root, "dir.png"), ImageUnsupported},
		{"oversize", filepath.Join(root, "big.png"), ImageTooLarge},
		{"missing", filepath.Join(root, "nope.png"), ImageNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := ReadImage(sb, protocol.ReadImageReqPayload{Path: tc.path})
			if res.Code != tc.code {
				t.Fatalf("code = %q (%s), want %q", res.Code, res.Error, tc.code)
			}
			if len(res.Data) != 0 {
				t.Fatal("rejected request returned data")
			}
		})
	}
}
