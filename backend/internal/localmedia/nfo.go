package localmedia

import (
	"encoding/xml"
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
	data, err := readSibling(root, path, maxSize)
	if err != nil {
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
