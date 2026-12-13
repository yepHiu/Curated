package localmedia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

var (
	ErrLookupDisabled = errors.New("manual source disabled")
	ErrLookupFailed   = errors.New("wikidata lookup failed")
	entityPattern     = regexp.MustCompile(`^Q[1-9][0-9]{0,11}$`)
)

type wikidataLookup func(context.Context, string, []string) (string, string, error)

func (s *Service) policyChanged(library string) {
	s.changed[library]++
	if cancel := s.lookups[library]; cancel != nil {
		cancel()
	}
}

// Only an explicit request supplies the entity. No local title, path, identifier
// or history enters the provider request. Never retry on another provider.
func (s *Service) Wikidata(ctx context.Context, library, movie string, req *contracts.LocalWikidataRequest) error {
	s.policy.Lock()
	defer s.policy.Unlock()
	revision, allowed, err := s.store.LocalWikidataPolicy(ctx, library, movie)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrLookupDisabled
	}
	if s.lookups[library] != nil {
		return storage.ErrLibraryConflict
	}
	if req == nil {
		return s.store.ClearLocalWikidata(ctx, library, movie)
	}
	languages := map[string][]string{"zh-CN": {"zh-hans", "zh", "mul", "en"}, "ja": {"ja", "mul", "en"}, "en": {"en", "mul"}}[req.Language]
	if !entityPattern.MatchString(req.EntityID) || len(languages) == 0 {
		return storage.ErrLibraryInvalid
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	s.lookups[library] = cancel
	defer delete(s.lookups, library)
	title, description, err := func() (string, string, error) {
		// Never hold the policy lock during network I/O. Revocation can cancel this request.
		s.policy.Unlock()
		defer s.policy.Lock()
		return s.fetchWikidata(requestCtx, req.EntityID, languages)
	}()
	if errors.Is(requestCtx.Err(), context.Canceled) {
		return storage.ErrLibraryConflict
	}
	if err != nil || requestCtx.Err() != nil {
		return ErrLookupFailed
	}
	return s.store.SaveLocalWikidata(requestCtx, library, movie, revision, req.EntityID, title, description)
}

func lookupWikidata(ctx context.Context, id string, languages []string) (string, string, error) {
	params := url.Values{"action": {"wbgetentities"}, "ids": {id}, "props": {"labels|descriptions"}, "languages": {strings.Join(languages, "|")}, "format": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.wikidata.org/w/api.php?"+params.Encode(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Curated/1.0 (https://github.com/yepHiu/Curated)")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", ErrLookupFailed
	}
	const limit = 256 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return "", "", ErrLookupFailed
	}
	return parseWikidata(data, id, languages)
}
func parseWikidata(data []byte, id string, languages []string) (string, string, error) {
	type values map[string]struct{ Value string }
	var response struct {
		Entities map[string]struct {
			ID, Type             string
			Labels, Descriptions values
		}
	}
	if json.Unmarshal(data, &response) != nil {
		return "", "", ErrLookupFailed
	}
	entity := response.Entities[id]
	if entity.ID != id || entity.Type != "item" {
		return "", "", ErrLookupFailed
	}
	pick := func(v values, maxLen int) string {
		for _, lang := range languages {
			if t := strings.TrimSpace(v[lang].Value); t != "" && len(t) <= maxLen && !strings.ContainsRune(t, 0) {
				return t
			}
		}
		return ""
	}
	title := pick(entity.Labels, 1024)
	if title == "" {
		return "", "", ErrLookupFailed
	}
	return title, pick(entity.Descriptions, 4096), nil
}
