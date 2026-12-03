package tencentvideo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestClient(baseURL string) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.SitemapURL = baseURL + "/sitemap.xml"
	cfg.Rate = 0
	cfg.Retries = 0
	return NewClient(cfg)
}

const sampleSitemapXML = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>https://v.qq.com/x/cover/mzc0039py3zx5if.html</loc><priority>1</priority></url>
  <url><loc>https://v.qq.com/x/cover/mzc003z1s7jpryz.html</loc><priority>1</priority></url>
  <url><loc>https://v.qq.com/x/cover/mzc003z1s7jpryz/episode1.html</loc><priority>0.8</priority></url>
</urlset>`

const sampleCoverHTML = `<!DOCTYPE html>
<html>
<head>
<meta property="og:title" content="测试剧集_腾讯视频">
<meta property="og:description" content="这是一部测试剧集的简介">
<meta property="og:image" content="https://example.com/cover.jpg">
<meta property="og:type" content="video.episode">
<meta property="og:url" content="https://v.qq.com/x/cover/mzc0039py3zx5if.html">
<meta property="og:site_name" content="腾讯视频">
</head>
<body>Test</body>
</html>`

func TestHot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap-hot.xml":
			w.Header().Set("Content-Type", "application/xml")
			w.Write([]byte(sampleSitemapXML))
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(sampleCoverHTML))
		}
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	shows, err := c.Hot(context.Background(), "", 5)
	if err != nil {
		t.Fatalf("Hot: %v", err)
	}
	if len(shows) == 0 {
		t.Fatal("Hot: got 0 shows")
	}
	if shows[0].Title != "测试剧集" {
		t.Errorf("Title = %q, want %q", shows[0].Title, "测试剧集")
	}
	if shows[0].Type != "tv" {
		t.Errorf("Type = %q, want tv", shows[0].Type)
	}
}

func TestVideoDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(sampleCoverHTML))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	show, err := c.fetchCover(context.Background(), "mzc0039py3zx5if")
	if err != nil {
		t.Fatalf("fetchCover: %v", err)
	}
	if show.ID != "mzc0039py3zx5if" {
		t.Errorf("ID = %q", show.ID)
	}
	if show.Description != "这是一部测试剧集的简介" {
		t.Errorf("Description = %q", show.Description)
	}
	if show.CoverURL != "https://example.com/cover.jpg" {
		t.Errorf("CoverURL = %q", show.CoverURL)
	}
}

func TestParseSitemap(t *testing.T) {
	urls, err := parseSitemap([]byte(sampleSitemapXML))
	if err != nil {
		t.Fatalf("parseSitemap: %v", err)
	}
	if len(urls) != 3 {
		t.Errorf("got %d urls, want 3", len(urls))
	}
}

func TestExtractCoverID(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://v.qq.com/x/cover/mzc0039py3zx5if.html", "mzc0039py3zx5if"},
		{"https://v.qq.com/x/cover/mzc0039py3zx5if/ep1.html", "mzc0039py3zx5if"},
		{"https://example.com/other", ""},
	}
	for _, tc := range cases {
		got := extractCoverID(tc.in)
		if got != tc.want {
			t.Errorf("extractCoverID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseOGP(t *testing.T) {
	ogp := parseOGP(sampleCoverHTML)
	if ogp["og:title"] != "测试剧集_腾讯视频" {
		t.Errorf("og:title = %q", ogp["og:title"])
	}
	if ogp["og:type"] != "video.episode" {
		t.Errorf("og:type = %q", ogp["og:type"])
	}
}

func TestCleanTitle(t *testing.T) {
	cases := []struct{ in, want string }{
		{"测试剧集_腾讯视频", "测试剧集"},
		{"测试剧集_高清1080P在线观看平台_腾讯视频", "测试剧集"},
		{"测试剧集", "测试剧集"},
		{"测试剧集 - 腾讯视频", "测试剧集"},
	}
	for _, tc := range cases {
		got := cleanTitle(tc.in)
		if got != tc.want {
			t.Errorf("cleanTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.fetchCover(context.Background(), "testid")
	if err != ErrBlocked {
		t.Errorf("expected ErrBlocked, got %v", err)
	}
}

func TestNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	_, err := c.fetchCover(context.Background(), "testid")
	if err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/x/search/" {
			// Search page with embedded cover links
			w.Write([]byte(`<html><body>
<a href="/x/cover/mzc0039py3zx5if.html">Show 1</a>
</body></html>`))
			return
		}
		// Cover page
		w.Write([]byte(sampleCoverHTML))
	}))
	defer srv.Close()

	c := newTestClient(srv.URL)
	shows, err := c.Search(context.Background(), "测试", "", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(shows) == 0 {
		t.Fatal("Search: got 0 shows")
	}
	if shows[0].ID != "mzc0039py3zx5if" {
		t.Errorf("show ID = %q", shows[0].ID)
	}
}
