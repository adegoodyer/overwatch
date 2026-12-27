package docs

import (
	"strings"
	"testing"
)

func TestParseChangelog(t *testing.T) {
	src := "# Changelog\n\nHow it is kept.\n\n## [Unreleased]\n\n### Added\n- a search box\n- a filter\n\n### Fixed\n- a typo\n\n### Added\n- a page\n\n" +
		"## [v1.2.0] - 2026-12-27 - The Big One\n\nAn introduction.\n\n### Changed\n- **colours**: softer\n  and warmer\n  - one below it\n\n```\n## 9.9.9 isn't a release\n```\n\n" +
		"## 1.1.0 (2026-11-02)\n- first\n\n## [1.0.0](https://example.com/v1.0.0)\n"
	got := ParseChangelog([]byte(src))
	if len(got) != 4 {
		t.Fatalf("%d releases: %+v", len(got), got)
	}
	if r := got[0]; !r.Unreleased || r.Version != "" || r.Changes != 4 || len(r.Groups) != 2 || r.Groups[0] != (Group{"Added", 3}) || r.Line != 5 {
		t.Errorf("unreleased: %+v", r)
	}
	if r := got[1]; r.Version != "v1.2.0" || r.Date != "2026-12-27" || r.Title != "The Big One" || r.Changes != 1 || !strings.HasPrefix(string(r.Body), "An introduction.") || !strings.Contains(string(r.Body), "9.9.9") {
		t.Errorf("1.2.0: %+v %s", r, r.Body)
	}
	if r := got[2]; r.Version != "1.1.0" || r.Date != "2026-11-02" || r.Title != "" || r.Changes != 1 || string(r.Body) != "- first" {
		t.Errorf("1.1.0: %+v %s", r, r.Body)
	}
	if r := got[3]; r.Version != "1.0.0" || r.Date != "" || r.Changes != 0 || len(r.Body) != 0 {
		t.Errorf("1.0.0: %+v %s", r, r.Body)
	}
	for _, none := range []string{"", "# Changelog\n", "# Notes\n\n## 3 things to know\n- one\n"} {
		if got := ParseChangelog([]byte(none)); len(got) != 0 {
			t.Errorf("%q: %+v", none, got)
		}
	}
}
