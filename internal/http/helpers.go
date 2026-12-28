package http

import (
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"
)

// helpers are the template functions the pages share.
var helpers = template.FuncMap{
	"pie": pie,
	"bar": progressBar,
	// esc escapes one path segment of a URL
	"esc": url.PathEscape,
	// qesc escapes a query value
	"qesc": url.QueryEscape,
	// when is a moment as a <time> the page script puts in the reader's own time zone; UTC until it does
	"when": func(t time.Time) template.HTML {
		if t.IsZero() {
			return "-"
		}
		u := t.UTC()
		return template.HTML(`<time datetime="` + u.Format(time.RFC3339) + `">` + u.Format("2 Jan 15:04") + ` UTC</time>`) //nolint:gosec // only digits and month names
	},
	// since is how long ago a moment was, which the page script works out and keeps current
	"since": func(t time.Time) template.HTML {
		if t.IsZero() {
			return "-"
		}
		u := t.UTC()
		return template.HTML(`<time data-since datetime="` + u.Format(time.RFC3339) + `">since ` + u.Format("2 Jan 15:04") + ` UTC</time>`) //nolint:gosec // only digits and month names
	},
	"percent": percent,
	"share":   shareOf,
	"tokens":  tokens,
	"weekday": weekday,
	"add":     func(a, b int) int { return a + b },
	// phaseid is a phase's id as the doc wrote it (0, 1a, D, X) - "" for one overwatch made from a heading, which the
	// title already says
	"args": func(v ...string) []string { return v },
	"phaseid": func(id string) string {
		if len(id) > 4 {
			return ""
		}
		return id
	},
	"html":   func(s string) template.HTML { return template.HTML(s) }, //nolint:gosec // only render's sanitised output is passed in
	"plural": plural,
	"lower":  strings.ToLower,
	"list":   func(xs ...any) []any { return xs },
	// day is a date as people write it: 2026-12-27 as 27 Dec 2026
	"day": func(s string) string {
		t, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return s
		}
		return t.Format("2 Jan 2006")
	},
}

// plural is a count with its noun.
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// progressBar is progress as a line that fills, beside a count that says the same.
func progressBar(done, total int) template.HTML {
	if total <= 0 {
		return ""
	}
	return template.HTML(fmt.Sprintf(`<svg class="meter%s" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><rect width="100" height="4"/><rect class="fill" width="%d" height="4"/></svg>`, //nolint:gosec // numbers
		map[bool]string{true: " full"}[done >= total], done*100/total))
}

// pie is progress as a small pie beside its count. Finished, it is a tick and quiet: there is nothing left to look at.
// what says what is counted, for the tooltip and a screen reader.
func pie(done, total int, what string) template.HTML {
	if total <= 0 {
		return ""
	}
	if done >= total {
		return template.HTML(fmt.Sprintf(`<span class="pie full" title="all %s"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7"/></svg><span class="count">%d / %d</span><span class="sr-only"> %s</span></span>`, //nolint:gosec // numbers and escaped text
			template.HTMLEscapeString(what), done, total, template.HTMLEscapeString(what)))
	}
	pct := done * 100 / total
	return template.HTML(fmt.Sprintf(`<span class="pie" title="%d%% of %s"><svg viewBox="0 0 16 16" aria-hidden="true"><circle class="rim" cx="8" cy="8" r="7"/><circle class="slice" cx="8" cy="8" r="2.75" pathLength="100" stroke-dasharray="%d 100" transform="rotate(-90 8 8)"/></svg><span class="count">%d / %d</span><span class="sr-only"> %s</span></span>`, //nolint:gosec // numbers and escaped text
		pct, template.HTMLEscapeString(what), pct, done, total, template.HTMLEscapeString(what)))
}
