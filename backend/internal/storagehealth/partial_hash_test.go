package storagehealth

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestComputePartialHash_SmallAndLargeFiles(t *testing.T) {
	dir := t.TempDir()
	smallPath := filepath.Join(dir, "small.bin")
	if err := os.WriteFile(smallPath, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	h1, s1, err := ComputePartialHash(smallPath)
	if err != nil || s1 != 11 || len(h1) != 64 {
		t.Fatalf("small hash=%q size=%d err=%v", h1, s1, err)
	}

	largeA := filepath.Join(dir, "large-a.bin")
	largeB := filepath.Join(dir, "large-b.bin")
	buf := bytes.Repeat([]byte("A"), 1<<20) // 1 MiB
	if err := os.WriteFile(largeA, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	buf[len(buf)/2] = 'Z' // flip one byte in the middle window
	if err := os.WriteFile(largeB, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	ha, sa, err := ComputePartialHash(largeA)
	if err != nil || sa != 1<<20 {
		t.Fatalf("largeA err=%v size=%d", err, sa)
	}
	hb, _, err := ComputePartialHash(largeB)
	if err != nil {
		t.Fatalf("largeB err=%v", err)
	}
	if ha == hb {
		t.Fatal("expected middle-byte mutation to produce a different partial hash")
	}
}

func TestReadFileIdentity(t *testing.T) {
	p := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(p, []byte("abc123"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := ReadFileIdentity(p)
	if err != nil {
		t.Fatalf("ReadFileIdentity: %v", err)
	}
	if id.Size != 6 || id.OSFileID == "" {
		t.Fatalf("unexpected identity: %+v", id)
	}
}

func benchmarkPartialHashSize(b *testing.B, size int64) {
	p := filepath.Join(b.TempDir(), "sample.mp4")
	f, err := os.Create(p)
	if err != nil {
		b.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		b.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("HEAD"), 0); err != nil {
		_ = f.Close()
		b.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("TAIL"), size-4); err != nil {
		_ = f.Close()
		b.Fatal(err)
	}
	_ = f.Close()

	b.SetBytes(192 * 1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := ComputePartialHash(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkComputePartialHash_1MiB(b *testing.B)   { benchmarkPartialHashSize(b, 1<<20) }
func BenchmarkComputePartialHash_10MiB(b *testing.B)  { benchmarkPartialHashSize(b, 10<<20) }
func BenchmarkComputePartialHash_100MiB(b *testing.B) { benchmarkPartialHashSize(b, 100<<20) }
