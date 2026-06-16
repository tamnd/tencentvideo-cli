package tencentvideo

// Show holds all the public metadata for a Tencent Video show or cover.
type Show struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	Description string `json:"description"`
	CoverURL    string `json:"cover_url"`
	URL         string `json:"url"`
	Year        string `json:"year,omitempty"`
	Score       string `json:"score,omitempty"`
	SiteName    string `json:"site_name,omitempty"`
}

// coverURL builds the canonical cover page URL from a cover ID.
func coverPageURL(id string) string {
	return BaseURL + "/x/cover/" + id + ".html"
}
