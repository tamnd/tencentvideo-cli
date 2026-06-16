package tencentvideo

import (
	"testing"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "tencentvideo" {
		t.Errorf("Scheme = %q, want tencentvideo", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "txv" {
		t.Errorf("Identity.Binary = %q, want txv", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in      string
		wantTyp string
		wantID  string
		wantErr bool
	}{
		{"mzc0039py3zx5if", "cover", "mzc0039py3zx5if", false},
		{"https://v.qq.com/x/cover/mzc0039py3zx5if.html", "cover", "mzc0039py3zx5if", false},
		{"", "", "", true},
		{"some invalid text!", "", "", true},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Classify(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("Classify(%q): unexpected error %v", tc.in, err)
			continue
		}
		if typ != tc.wantTyp || id != tc.wantID {
			t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)",
				tc.in, typ, id, tc.wantTyp, tc.wantID)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("cover", "mzc0039py3zx5if")
	want := BaseURL + "/x/cover/mzc0039py3zx5if.html"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}

	_, err = Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("expected error for unknown uriType")
	}
}

func TestOgTypeToCanonical(t *testing.T) {
	cases := []struct{ in, want string }{
		{"video.episode", "tv"},
		{"video.movie", "movie"},
		{"video.other", "variety"},
		{"", "unknown"},
	}
	for _, tc := range cases {
		got := ogTypeToCanonical(tc.in)
		if got != tc.want {
			t.Errorf("ogTypeToCanonical(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsCoverURL(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://v.qq.com/x/cover/mzc0039py3zx5if.html", true},
		{"https://v.qq.com/x/cover/mzc0039py3zx5if/ep1.html", false},
		{"https://v.qq.com/x/page/abc.html", false},
	}
	for _, tc := range cases {
		got := isCoverURL(tc.in)
		if got != tc.want {
			t.Errorf("isCoverURL(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
