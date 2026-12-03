package tencentvideo

import (
	"context"
	"fmt"
)

// Hot returns up to limit hot/trending shows from the Tencent Video hot sitemap.
// It fetches the sitemap, filters to cover-level URLs, then resolves each
// cover page for OGP metadata.
func (c *Client) Hot(ctx context.Context, contentType string, limit int) ([]Show, error) {
	if limit <= 0 {
		limit = 20
	}

	// Fetch the hot sitemap directly
	sitemapURL := fmt.Sprintf("%s/sitemap-hot.xml", c.cfg.BaseURL)
	body, err := c.get(ctx, sitemapURL)
	if err != nil {
		return nil, fmt.Errorf("tencentvideo hot: fetch sitemap: %w", err)
	}

	urls, err := parseSitemap(body)
	if err != nil {
		return nil, err
	}

	// Collect unique cover IDs from the sitemap
	seen := map[string]bool{}
	var coverIDs []string
	for _, u := range urls {
		if !isCoverURL(u.Loc) {
			continue
		}
		id := extractCoverID(u.Loc)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		coverIDs = append(coverIDs, id)
		if len(coverIDs) >= limit*3 { // gather more than needed to allow for type filtering
			break
		}
	}

	if len(coverIDs) == 0 {
		return nil, nil
	}

	// Resolve each cover ID to a Show
	var out []Show
	for _, id := range coverIDs {
		if len(out) >= limit {
			break
		}
		show, err := c.fetchCover(ctx, id)
		if err != nil {
			// Skip covers that fail individually
			continue
		}
		if contentType != "" && show.Type != contentType {
			continue
		}
		out = append(out, *show)
	}
	return out, nil
}

// fetchCover fetches a cover page and parses its OGP metadata into a Show.
func (c *Client) fetchCover(ctx context.Context, coverID string) (*Show, error) {
	pageURL := c.cfg.BaseURL + "/x/cover/" + coverID + ".html"
	body, err := c.get(ctx, pageURL)
	if err != nil {
		return nil, err
	}
	return parseShowFromHTML(coverID, string(body)), nil
}

// parseShowFromHTML builds a Show from the OGP tags in an HTML page.
func parseShowFromHTML(id, html string) *Show {
	ogp := parseOGP(html)
	title := cleanTitle(ogp["og:title"])
	if title == "" {
		title = cleanTitle(ogp["twitter:title"])
	}
	description := ogp["og:description"]
	if description == "" {
		description = ogp["twitter:description"]
	}
	coverURL := ogp["og:image"]
	if coverURL == "" {
		coverURL = ogp["twitter:image"]
	}
	ogType := ogp["og:type"]
	canonicalURL := ogp["og:url"]
	if canonicalURL == "" {
		canonicalURL = coverPageURL(id)
	}
	siteName := ogp["og:site_name"]

	return &Show{
		ID:          id,
		Title:       title,
		Type:        ogTypeToCanonical(ogType),
		Description: description,
		CoverURL:    coverURL,
		URL:         canonicalURL,
		SiteName:    siteName,
	}
}
