package server

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestImportCopyBuffers(t *testing.T) {
	for _, kind := range []string{"movie", "photo", "chunk"} {
		for _, value := range []byte{'a', 'b'} {
			t.Run(kind+string(value), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				copyFile := func(name string, r io.Reader) (int64, error) {
					path := filepath.Join(dir, name)
					switch kind {
					case "photo":
						return copyPhotoImportPart(root, name, r, func(int64) {})
					case "chunk":
						if err := createSizedStagingFile(path, 0); err != nil {
							t.Fatal(err)
						}
						return writeMovieImportChunk(path, r, 0, 0, 1<<20, new(time.Duration))
					default:
						return copyImportPartToFile(path, r, nil)
					}
				}
				interrupted := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF))
				if n, err := copyFile("failed", interrupted); n != 7 || !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("interrupted copy: n=%d err=%v", n, err)
				}
				want := bytes.Repeat([]byte{value}, 256*1024+3)
				if n, err := copyFile("ok", iotest.HalfReader(bytes.NewReader(want))); err != nil || n != int64(len(want)) {
					t.Fatalf("copy: n=%d err=%v", n, err)
				}
				got, err := os.ReadFile(filepath.Join(dir, "ok"))
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("unexpected file contents, err=%v", err)
				}
			})
		}
	}
}

func BenchmarkMovieImportChunk(b *testing.B) {
	path := filepath.Join(b.TempDir(), "file.part")
	payload := make([]byte, 256<<10)
	size := int64(len(payload))
	if err := createSizedStagingFile(path, size); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(size)
	for b.Loop() {
		if _, err := writeMovieImportChunk(path, bytes.NewReader(payload), 0, size, size, new(time.Duration)); err != nil {
			b.Fatal(err)
		}
	}
}
