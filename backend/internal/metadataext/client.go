package metadataext

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"curated-backend/internal/executil"
	"curated-backend/internal/scraper"
)

type Client struct {
	path, sha        string
	timeout          time.Duration
	names, preferred []string
}

var _ Provider = (*Client)(nil)
var errIntegrity = errors.New("check metadata extension path and SHA-256")

func (c *Client) verify() error {
	if !filepath.IsAbs(c.path) || filepath.Clean(c.path) != c.path || len(c.sha) != 64 {
		return errIntegrity
	}
	info, err := os.Lstat(c.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<20 {
		return errIntegrity
	}
	file, err := os.Open(c.path)
	if err != nil {
		return errIntegrity
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, io.LimitReader(file, 256<<20+1)); err != nil || hex.EncodeToString(hash.Sum(nil)) != c.sha {
		return errIntegrity
	}
	return nil
}
func New(path, sha string, timeout time.Duration) (*Client, error) {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	c := &Client{path: path, sha: strings.ToLower(sha), timeout: min(timeout, 10*time.Minute)}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	info, err := c.call(ctx, request{Method: "describe"})
	if err != nil {
		return nil, err
	}
	if len(info.Names) == 0 {
		return nil, errProtocol
	}
	c.names = info.Names
	c.preferred = info.Preferred
	return c, nil
}

type boundedOutput struct{ buf bytes.Buffer }

func (o *boundedOutput) Write(p []byte) (int, error) {
	if o.buf.Len()+len(p) > maxResponse+maxRequest {
		return 0, errProtocol
	}
	return o.buf.Write(p)
}
func (c *Client) call(ctx context.Context, req request) (response, error) {
	var result response
	if err := ctx.Err(); err != nil {
		return result, err
	}
	req.Protocol = Protocol
	req.Timeout = c.timeout
	data, err := json.Marshal(req)
	if err != nil || len(data) > maxRequest {
		return result, errProtocol
	}
	if err = c.verify(); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout+5*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "curated-metadata-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(dir)
	cmd := executil.CommandContext(ctx, c.path, Protocol)
	cmd.Dir = dir
	// Inherit only the Server's proxy bridge and platform runtime variables.
	for _, name := range []string{"SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"} {
		if val, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+val)
		}
	}
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	var output boundedOutput
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = &output
	cmd.WaitDelay = time.Second
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, errors.New("metadata extension failed to run")
	}
	// Some SDK packages write startup diagnostics before main. Accept only
	// the final framed record. JSON strings cannot contain a literal RS.
	_, payload, ok := bytes.Cut(output.buf.Bytes(), []byte{0x1e})
	if !ok || len(payload) > maxResponse || json.Unmarshal(payload, &result) != nil || result.Protocol != Protocol {
		return response{}, errProtocol
	}
	if result.Failed {
		return result, errors.New("metadata provider request failed")
	}
	return result, nil
}
func (c *Client) ListProviders() []string { return slices.Clone(c.names) }
func (c *Client) PreferredMovieProviderChain(strategy string) []string {
	if strategy == "auto-cn-friendly" {
		return slices.Clone(c.preferred)
	}
	return nil
}
func (c *Client) Scrape(ctx context.Context, id, number string, opts scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	r, e := c.call(ctx, request{Method: "movie", ID: id, Query: number, Options: opts})
	return r.Movie, e
}
func (c *Client) ScrapeWishlist(ctx context.Context, id, number string, opts scraper.MovieScrapeOptions) (scraper.Metadata, error) {
	r, e := c.call(ctx, request{Method: "wishlist", ID: id, Query: number, Options: opts})
	return r.Movie, e
}
func (c *Client) ScrapeActor(ctx context.Context, name string) (scraper.ActorProfile, error) {
	r, e := c.call(ctx, request{Method: "actor", Query: name})
	return r.Actor, e
}
func (c *Client) SearchTitles(ctx context.Context, keyword string, limit int) ([]scraper.TitleHit, error) {
	r, e := c.call(ctx, request{Method: "titles", Query: keyword, Limit: limit})
	return r.Hits, e
}
func (c *Client) CheckProviderHealth(ctx context.Context, name string) (string, int64, error) {
	r, e := c.call(ctx, request{Method: "health", Query: name})
	return r.Status, r.Latency, e
}
