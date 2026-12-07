package run

import (
	"crypto/sha256"
	"encoding/json"
	"hash"
	"slices"
	"strconv"

	"curated-backend/internal/agent/core"
)

// Track outstanding reads by their arguments. Recovering one request cannot
// erase an independent failure or an unread page of another filtered query.
type retrievalProgress struct {
	failures map[[32]byte]bool
	pages    map[[32]byte]unreadPage
}

type unreadPage struct {
	next                      [32]byte
	additionalMovieCandidates bool
}

func (p *retrievalProgress) incomplete(singleRecommendation bool) bool {
	if len(p.failures) > 0 {
		return true
	}
	for _, page := range p.pages {
		if !singleRecommendation || !page.additionalMovieCandidates {
			return true
		}
	}
	return false
}

func newRetrievalProgress() retrievalProgress {
	return retrievalProgress{failures: make(map[[32]byte]bool), pages: make(map[[32]byte]unreadPage)}
}

func readKey(name string, args []byte) [32]byte {
	return sha256.Sum256([]byte(name + "\x00" + string(args)))
}

func (p *retrievalProgress) observe(name string, args json.RawMessage, def core.ToolDefinition, result core.Result) {
	key := readKey(name, args)
	if !result.OK {
		p.failures[key] = true
		return
	}
	delete(p.failures, key)
	delete(p.pages, key)
	for previous, page := range p.pages {
		if page.next == key {
			delete(p.pages, previous)
		}
	}
	if !result.Truncated {
		return
	}
	// A byte-truncated record or an unknown cursor stays incomplete until the
	// same call succeeds in full. Offset and opaque-cursor tools advertise
	// their continuation argument in the registry.
	p.pages[key] = unreadPage{next: key}
	var fields map[string]any
	if result.NextCursor == "" || json.Unmarshal(args, &fields) != nil || fields == nil {
		return
	}
	if _, ok := def.ParamsSchema.Properties["cursor"]; ok {
		fields["cursor"] = result.NextCursor
	} else if _, ok := def.ParamsSchema.Properties["offset"]; ok {
		offset, err := strconv.Atoi(result.NextCursor)
		if err != nil {
			return
		}
		fields["offset"] = offset
	} else {
		return
	}
	encoded, _ := json.Marshal(fields)
	next := readKey(name, encoded)
	p.pages[key] = unreadPage{next: next, additionalMovieCandidates: next != key && (name == "search_movies" || name == core.SearchProviderTitlesName)}
}

// Compare complete model-requested batches, after all sibling tool results
// have been returned. Ignore generated reference IDs and tool-call IDs.
func fingerprintRead(request, observation hash.Hash, name string, args json.RawMessage, result core.Result) {
	result.AnswerRefs = nil
	key := readKey(name, args)
	request.Write(key[:])
	_ = json.NewEncoder(observation).Encode(result)
}

// Remember a short window so alternating the same two reads also triggers a
// change of approach. A new observation resets the consecutive repeat count.
type repeatedReads struct {
	recent  []readBatch
	repeats int
}

type readBatch struct{ request, observation [32]byte }

func (r *repeatedReads) observe(batch readBatch) int {
	last := slices.IndexFunc(r.recent, func(b readBatch) bool { return b.request == batch.request })
	if last >= 0 && r.recent[last].observation == batch.observation {
		r.repeats++
	} else {
		r.repeats = 0
	}
	if last >= 0 {
		r.recent = slices.Delete(r.recent, last, last+1)
	} else if len(r.recent) == 4 {
		r.recent = r.recent[1:]
	}
	r.recent = append(r.recent, batch)
	return r.repeats
}
