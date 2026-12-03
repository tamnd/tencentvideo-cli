// Package tencentvideo is the library behind the txv command line:
// the HTTP client, request shaping, and the typed data models for Tencent
// Video (腾讯视频, v.qq.com).
//
// Tencent Video does not expose a public REST API. This package reads data
// through two open mechanisms:
//
//  1. XML sitemaps at https://v.qq.com/sitemap*.xml listing cover and episode
//     URLs for hot, TV, movie, variety, and other content types.
//
//  2. OGP/SSR HTML on individual cover pages
//     (https://v.qq.com/x/cover/<cid>.html) which contain standard
//     og:title, og:description, og:image, and og:type meta tags.
//
// The Googlebot user-agent is used by default; it improves SSR completeness
// and avoids JS-rendered pages.
package tencentvideo

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultUserAgent mimics Googlebot to get full SSR HTML from v.qq.com.
	DefaultUserAgent = "Googlebot/2.1 (+http://www.google.com/bot.html)"

	// Host is the primary site hostname.
	Host = "v.qq.com"

	// BaseURL is the root of the site.
	BaseURL = "https://v.qq.com"

	// SitemapURL is the main sitemap index.
	SitemapURL = "https://v.qq.com/sitemap.xml"
)

// ErrNotFound signals that the requested cover does not exist.
var ErrNotFound = fmt.Errorf("tencentvideo: not found")

// ErrBlocked signals that the server is blocking the client (HTTP 403 or CAPTCHA).
var ErrBlocked = fmt.Errorf("tencentvideo: access blocked")

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL    string
	SitemapURL string
	UserAgent  string
	Rate       time.Duration
	Retries    int
	Timeout    time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:    BaseURL,
		SitemapURL: SitemapURL,
		UserAgent:  DefaultUserAgent,
		Rate:       500 * time.Millisecond,
		Retries:    3,
		Timeout:    30 * time.Second,
	}
}

// Client is a rate-limited HTTP client for Tencent Video.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// pace enforces the minimum gap between requests.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	elapsed := time.Since(c.last)
	if elapsed < c.cfg.Rate {
		time.Sleep(c.cfg.Rate - elapsed)
	}
	c.last = time.Now()
}

// get fetches a URL and returns the body bytes.
func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.doGet(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) doGet(ctx context.Context, url string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusForbidden {
		return nil, false, ErrBlocked
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("tencentvideo: http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("tencentvideo: http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}

	// CAPTCHA detection
	if isCaptchaPage(b) {
		return nil, false, ErrBlocked
	}
	return b, false, nil
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

func isCaptchaPage(body []byte) bool {
	preview := strings.ToLower(string(body[:minInt(len(body), 2000)]))
	hasOG := strings.Contains(preview, "og:")
	hasCaptcha := strings.Contains(preview, "captcha") || strings.Contains(preview, "verify")
	return hasCaptcha && !hasOG
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// --- Sitemap types ---

// SitemapIndex is the root sitemap index.
type SitemapIndex struct {
	XMLName  xml.Name       `xml:"sitemapindex"`
	Sitemaps []SitemapEntry `xml:"sitemap"`
}

// SitemapEntry is one sub-sitemap in the index.
type SitemapEntry struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

// URLSet is a sitemap URL list.
type URLSet struct {
	XMLName xml.Name        `xml:"urlset"`
	URLs    []SitemapURLEntry `xml:"url"`
}

// SitemapURLEntry is one entry in a URLSet.
type SitemapURLEntry struct {
	Loc      string `xml:"loc"`
	Priority string `xml:"priority"`
}

// parseSitemap parses a URLSet XML body.
func parseSitemap(body []byte) ([]SitemapURLEntry, error) {
	var us URLSet
	if err := xml.Unmarshal(body, &us); err != nil {
		return nil, fmt.Errorf("tencentvideo: parse sitemap: %w", err)
	}
	return us.URLs, nil
}

// parseSitemapIndex parses a sitemap index XML body.
func parseSitemapIndex(body []byte) ([]SitemapEntry, error) {
	var si SitemapIndex
	if err := xml.Unmarshal(body, &si); err != nil {
		return nil, fmt.Errorf("tencentvideo: parse sitemap index: %w", err)
	}
	return si.Sitemaps, nil
}

var coverURLRE = regexp.MustCompile(`/x/cover/([a-z0-9]+)`)

// extractCoverID extracts the cover ID from a v.qq.com cover URL.
func extractCoverID(loc string) string {
	m := coverURLRE.FindStringSubmatch(loc)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

// isCoverURL returns true for cover-level URLs (not episode-specific).
func isCoverURL(loc string) bool {
	re := regexp.MustCompile(`/x/cover/[a-z0-9]+\.html$`)
	return re.MatchString(loc)
}

var metaRE = regexp.MustCompile(
	`(?i)<meta[^>]+(?:property|name|itemprop)=["']([^"']+)["'][^>]+content=["']([^"']*)["'][^>]*>|` +
		`<meta[^>]+content=["']([^"']*)["'][^>]+(?:property|name|itemprop)=["']([^"']+)["'][^>]*>`)

// parseOGP extracts Open Graph Protocol meta tag values from HTML.
func parseOGP(htmlBody string) map[string]string {
	out := map[string]string{}
	for _, m := range metaRE.FindAllStringSubmatch(htmlBody, -1) {
		if m[1] != "" && m[2] != "" {
			out[m[1]] = m[2]
		} else if m[4] != "" && m[3] != "" {
			out[m[4]] = m[3]
		}
	}
	return out
}

// cleanTitle strips common Tencent Video title suffixes.
func cleanTitle(s string) string {
	suffixes := []string{
		"_高清1080P在线观看平台_腾讯视频",
		"_在线观看_腾讯视频",
		"_腾讯视频",
		" - 腾讯视频",
		"_高清在线观看_腾讯视频",
	}
	for _, suf := range suffixes {
		if strings.HasSuffix(s, suf) {
			return strings.TrimSuffix(s, suf)
		}
	}
	return s
}

// ogTypeToCanonical converts an OGP video type to a canonical string.
func ogTypeToCanonical(ogType string) string {
	switch strings.ToLower(ogType) {
	case "video.episode", "video.tv_show":
		return "tv"
	case "video.movie":
		return "movie"
	case "video.other":
		return "variety"
	default:
		if ogType != "" {
			return ogType
		}
		return "unknown"
	}
}
