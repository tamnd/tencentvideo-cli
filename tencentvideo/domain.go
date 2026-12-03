package tencentvideo

import (
	"context"
	"regexp"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the Tencent Video kit driver.
type Domain struct{}

// Info describes the scheme, hostnames, and binary identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme:  "tencentvideo",
		Aliases: []string{"txv", "vqq"},
		Hosts:   []string{Host},
		Identity: kit.Identity{
			Binary: "txv",
			Short:  "Read public Tencent Video (腾讯视频) data",
			Long: `txv reads public Tencent Video (腾讯视频, v.qq.com) data over plain HTTPS,
shapes it into clean records, and prints output that pipes into the rest of
your tools. No API key or login required.

Quick start:
  txv hot                        hot shows (20 results)
  txv hot --type movie -n 10     hot movies
  txv search "电视剧" -n 10       search shows
  txv video mzc0039py3zx5if      full show metadata
  txv hot -o json                JSON output

Note: v.qq.com may block non-China IPs. Use a proxy if needed.`,
			Site: Host,
			Repo: "https://github.com/tamnd/tencentvideo-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "hot",
		Group:   "shows",
		Summary: "List hot/trending shows",
		Args:    nil,
	}, hotOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "shows",
		Summary: "Search shows by keyword",
		Args:    []kit.Arg{{Name: "query", Help: "search keyword"}},
	}, searchOp)

	kit.Handle(app, kit.OpMeta{
		Name:     "video",
		Group:    "shows",
		Single:   true,
		Resolver: true,
		URIType:  "cover",
		Summary:  "Fetch a show by cover ID",
		Args:     []kit.Arg{{Name: "id", Help: "cover ID"}},
	}, videoOp)
}

// newClient builds a Client from the kit Config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- input structs ---

type hotInput struct {
	Type   string  `kit:"flag" help:"content type: movie, tv, variety, cartoon"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type searchInput struct {
	Query  string  `kit:"arg" help:"search keyword"`
	Type   string  `kit:"flag" help:"content type filter"`
	Limit  int     `kit:"flag,inherit" help:"max results" default:"20"`
	Client *Client `kit:"inject"`
}

type videoInput struct {
	ID     string  `kit:"arg" help:"cover ID"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func hotOp(ctx context.Context, in hotInput, emit func(Show) error) error {
	shows, err := in.Client.Hot(ctx, in.Type, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range shows {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func searchOp(ctx context.Context, in searchInput, emit func(Show) error) error {
	if in.Query == "" {
		return errs.Usage("txv search: query argument is required")
	}
	shows, err := in.Client.Search(ctx, in.Query, in.Type, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range shows {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func videoOp(ctx context.Context, in videoInput, emit func(*Show) error) error {
	id := cleanCoverID(in.ID)
	if id == "" {
		return errs.Usage("txv video: cover ID is required")
	}
	show, err := in.Client.fetchCover(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	return emit(show)
}

// Classify turns any accepted input into the canonical (uriType, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("tencentvideo: empty input")
	}
	// Extract cover ID from URL
	if strings.Contains(input, "v.qq.com") {
		id = extractCoverID(input)
		if id != "" {
			return "cover", id, nil
		}
	}
	// Bare cover ID (14-16 lowercase alphanumeric chars)
	if looksLikeCoverID(input) {
		return "cover", input, nil
	}
	return "", "", errs.Usage("tencentvideo: unrecognized reference: %q", input)
}

// Locate returns the canonical URL for a (uriType, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "cover":
		return coverPageURL(id), nil
	default:
		return "", errs.Usage("tencentvideo has no resource type %q", uriType)
	}
}

// mapErr converts library errors into kit error kinds.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if err == ErrNotFound {
		return errs.NotFound("%s", err.Error())
	}
	if err == ErrBlocked {
		return errs.RateLimited("%s", err.Error())
	}
	return err
}

var coverIDRE = regexp.MustCompile(`^[a-z0-9]{10,20}$`)

// looksLikeCoverID returns true when s looks like a Tencent Video cover ID.
func looksLikeCoverID(s string) bool {
	return coverIDRE.MatchString(s)
}

// cleanCoverID extracts the cover ID from a URL or bare ID.
func cleanCoverID(s string) string {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "v.qq.com") {
		return extractCoverID(s)
	}
	return s
}
