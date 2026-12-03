package tencentvideo

import (
	"context"
	"fmt"
	"regexp"
)

// Search returns up to limit shows matching keyword.
// It fetches the search page HTML, extracts cover IDs from anchor hrefs,
// then resolves each cover for OGP metadata.
func (c *Client) Search(ctx context.Context, keyword, contentType string, limit int) ([]Show, error) {
	if limit <= 0 {
		limit = 20
	}
	if keyword == "" {
		return nil, fmt.Errorf("tencentvideo search: keyword is required")
	}

	seen := map[string]bool{}
	var out []Show
	page := 1

	for len(out) < limit {
		ids, err := c.searchPage(ctx, keyword, page)
		if err != nil {
			if len(out) > 0 {
				break
			}
			return nil, err
		}
		if len(ids) == 0 {
			break
		}

		newIDs := 0
		for _, id := range ids {
			if len(out) >= limit {
				break
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			newIDs++
			show, err := c.fetchCover(ctx, id)
			if err != nil {
				continue
			}
			if contentType != "" && show.Type != contentType {
				continue
			}
			out = append(out, *show)
		}
		if newIDs == 0 {
			break // all IDs on this page were already seen; no progress
		}
		page++
	}
	return out, nil
}

var searchCoverRE = regexp.MustCompile(`/x/cover/([a-z0-9]+)\.html`)

// searchPage fetches one page of search results and returns the cover IDs found.
func (c *Client) searchPage(ctx context.Context, keyword string, page int) ([]string, error) {
	url := fmt.Sprintf("%s/x/search/?query=%s&channel_id=0&cur_page=%d",
		c.cfg.BaseURL, percentEncode(keyword), page)

	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}

	html := string(body)
	seen := map[string]bool{}
	var ids []string
	for _, m := range searchCoverRE.FindAllStringSubmatch(html, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			ids = append(ids, m[1])
		}
	}
	return ids, nil
}

// percentEncode encodes a string for use as a URL query value.
func percentEncode(s string) string {
	encoded := make([]byte, 0, len(s)*3)
	for i := 0; i < len(s); i++ {
		b := s[i]
		if isUnreservedByte(b) {
			encoded = append(encoded, b)
		} else {
			encoded = append(encoded, '%', nibbleToHex(b>>4), nibbleToHex(b&0xf))
		}
	}
	return string(encoded)
}

func isUnreservedByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
		b == '-' || b == '_' || b == '.' || b == '~'
}

func nibbleToHex(v byte) byte {
	if v < 10 {
		return '0' + v
	}
	return 'A' + v - 10
}
