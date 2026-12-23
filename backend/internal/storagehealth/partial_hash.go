package storagehealth

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
)

const partialHashChunkSize int64 = 64 * 1024 // 64 KiB

// ComputePartialHash computes a fast, bounded SHA-256 fingerprint from the file size
// plus up to three 64 KiB windows (head, middle, tail; max 192 KiB read per file).
func ComputePartialHash(path string) (hash string, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	size = info.Size()

	h := sha256.New()
	var sizeBuf [8]byte
	binary.LittleEndian.PutUint64(sizeBuf[:], uint64(size))
	_, _ = h.Write(sizeBuf[:])

	if size <= partialHashChunkSize*3 {
		if _, err := io.Copy(h, f); err != nil {
			return "", 0, err
		}
		return hex.EncodeToString(h.Sum(nil)), size, nil
	}

	buf := make([]byte, partialHashChunkSize)
	offsets := []int64{
		0,
		(size - partialHashChunkSize) / 2,
		size - partialHashChunkSize,
	}
	for _, off := range offsets {
		if _, err := f.ReadAt(buf, off); err != nil && err != io.EOF {
			return "", 0, err
		}
		_, _ = h.Write(buf)
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}
