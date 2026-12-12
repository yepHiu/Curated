package localmedia

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"curated-backend/internal/storage"
)

// Read only a sibling movie NFO. Ignore artwork paths, URLs and unsupported
// fields. Unusable sidecars never prevent indexing the underlying video.
func readNFO(root *os.Root, video string) storage.LocalNFO {
	const maxSize = 1 << 20
	path := strings.TrimSuffix(video, filepath.Ext(video)) + ".nfo"
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return storage.LocalNFO{}
	}
	f, err := root.Open(path)
	if err != nil {
		return storage.LocalNFO{}
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return storage.LocalNFO{}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(data) > maxSize {
		return storage.LocalNFO{}
	}
	var fields struct {
		XMLName xml.Name `xml:"movie"`
		Title   string   `xml:"title"`
		Year    string   `xml:"year"`
		IDs     []struct {
			Type string `xml:"type,attr"`
			ID   string `xml:",chardata"`
		} `xml:"uniqueid"`
	}
	if xml.Unmarshal(data, &fields) != nil {
		return storage.LocalNFO{}
	}
	result := storage.LocalNFO{}
	if title := strings.TrimSpace(fields.Title); len(title) <= 1024 {
		result.Title = title
	}
	if year, err := strconv.Atoi(strings.TrimSpace(fields.Year)); err == nil && year >= 1000 && year <= 9999 {
		result.Year = year
	}
	for _, v := range fields.IDs {
		kind := strings.ToLower(strings.TrimSpace(v.Type))
		id := strings.TrimSpace(v.ID)
		if (kind == "imdb" || kind == "tmdb" || kind == "tvdb") && id != "" && len(id) <= 128 && !strings.ContainsAny(id, "\r\n\t :/") {
			result.ExternalID = kind + ":" + id
			break
		}
	}
	return result
}
