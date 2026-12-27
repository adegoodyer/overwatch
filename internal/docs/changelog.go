package docs

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
)

// Release is one version in a changelog, or what is waiting for the next one.
type Release struct {
	Version    string // as written: v1.2.0 or 1.2.0; "" when Unreleased
	Date       string // 2026-12-27, or "" when the heading has none
	Title      string // what the heading says besides, if anything
	Unreleased bool
	Line       int
	Changes    int // its list items
	Groups     []Group
	Body       []byte // the markdown under its heading
}

// Group is one kind of change in a release, such as Added.
type Group struct {
	Name string
	N    int
}

var (
	releaseHeading = regexp.MustCompile(`(?i)^\[?(?:(?:version|release)\s+)?(v?\d+(?:\.\d+)+[^\]\s:,)]*|unreleased)\]?(.*)$`)
	releaseDate    = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

// ParseChangelog reads a changelog's releases in the order they are written. A release is a heading that starts with a
// version number or says Unreleased, which covers Keep a Changelog and what most release tools write. All of them are at
// the level of the first one, so a heading inside a release isn't taken for another.
func ParseChangelog(src []byte) []Release {
	p := parse(src)
	var out []Release
	level := 0
	for i, s := range p.sections {
		m := releaseHeading.FindStringSubmatch(plain(s.Text))
		if m == nil || (level > 0 && s.Level != level) {
			continue
		}
		level = s.Level
		r := Release{Version: m[1], Date: releaseDate.FindString(m[2]), Line: s.Line}
		if strings.EqualFold(m[1], "unreleased") {
			r.Version, r.Unreleased = "", true
		}
		r.Title = strings.Trim(strings.Replace(m[2], r.Date, "", 1), " -–—():,")
		end := len(p.starts) + 1 // the line after its last
		for _, next := range p.sections[i+1:] {
			if next.Level <= level {
				end = next.Line
				break
			}
		}
		r.Body = p.between(s.Line+1, end)
		for _, it := range p.items {
			if it.Line <= s.Line || it.Line >= end {
				continue
			}
			r.Changes++
			if n := len(it.Under); n > 0 && it.Under[n-1].Level > level {
				name := plain(it.Under[n-1].Text)
				if g := slices.IndexFunc(r.Groups, func(g Group) bool { return g.Name == name }); g >= 0 {
					r.Groups[g].N++
				} else {
					r.Groups = append(r.Groups, Group{Name: name, N: 1})
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// between is the text of lines from up to but not including to.
func (p *parsed) between(from, to int) []byte {
	if from > len(p.starts) {
		return nil
	}
	end := len(p.src)
	if to <= len(p.starts) {
		end = p.starts[to-1]
	}
	return bytes.TrimSpace(p.src[p.starts[from-1]:end])
}
