package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// browserHeaders make the request look like a visit from Firefox. Cloudflare
// adds some scripts, such as Web Analytics, only to pages that browsers ask for.
var browserHeaders = map[string]string{
	"User-Agent":      "Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0",
	"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	"Accept-Language": "en-GB,en;q=0.5",
}

// missingPath is requested to check the 404 page. It must never exist.
const missingPath = "/sitecheck-missing-page/"

// CheckLive compares the live site at opts.BaseURL with the build in
// opts.PublicDir. Every file must be served exactly as built, with the headers
// that _headers gives it, except that any long Strict-Transport-Security
// header will do, so that nothing added on the way to the browser, such
// as a script, goes unnoticed. It returns one message per problem, each starting
// with the address.
func CheckLive(opts Options, client *http.Client) ([]string, error) {
	base, err := url.Parse(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	names, err := listFiles(opts.PublicDir)
	if err != nil {
		return nil, err
	}
	rules, err := readHeaderRules(filepath.Join(opts.PublicDir, "_headers"))
	if err != nil {
		return nil, err
	}

	// The checker is used to explain how a changed page differs.
	c := &checker{opts: opts, base: base, files: map[string]bool{}, ids: map[string]map[string]bool{}}
	for _, name := range names {
		c.files[name] = true
		if path.Ext(name) == ".html" {
			doc, err := parseHTML(filepath.Join(opts.PublicDir, name))
			if err != nil {
				return nil, err
			}
			c.ids[name] = linkTargets(doc)
		}
	}

	var problems []string
	for _, name := range names {
		if name == "_headers" || name == "404.html" {
			continue // not served as files
		}
		urlPath := "/" + name
		if path.Base(name) == "index.html" {
			urlPath = strings.TrimSuffix(urlPath, "index.html")
		}
		problems = append(problems, c.checkLiveFile(client, rules, name, urlPath, http.StatusOK)...)
	}
	if c.files["404.html"] {
		problems = append(problems, c.checkLiveFile(client, rules, "404.html", missingPath, http.StatusNotFound)...)
	}
	return problems, nil
}

func (c *checker) checkLiveFile(client *http.Client, rules []headerRule, name, urlPath string, wantStatus int) []string {
	address := c.base.ResolveReference(&url.URL{Path: urlPath}).String()
	var problems []string
	report := func(format string, args ...any) {
		problems = append(problems, address+": "+fmt.Sprintf(format, args...))
	}

	want, err := os.ReadFile(filepath.Join(c.opts.PublicDir, name))
	if err != nil {
		report("%v", err)
		return problems
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		report("%v", err)
		return problems
	}
	for k, v := range browserHeaders {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		report("%v", err)
		return problems
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		report("%v", err)
		return problems
	}

	if resp.StatusCode != wantStatus {
		report("status %d, want %d", resp.StatusCode, wantStatus)
	}
	if err := checkHSTS(resp.Header.Values("Strict-Transport-Security")); err != "" {
		report("%s", err)
	}
	for _, h := range expectedHeaders(rules, urlPath) {
		if h.name == "Strict-Transport-Security" {
			continue // Cloudflare may set its own; checkHSTS checks it is long
		}
		if value := strings.Join(resp.Header.Values(h.name), ", "); value != h.value {
			if value == "" {
				report("no %s header", h.name)
			} else {
				report("%s header is %q, want %q", h.name, value, h.value)
			}
		}
	}

	if bytes.Equal(got, want) {
		return problems
	}
	report("differs from the build in %s", name)
	if path.Ext(name) != ".html" {
		return problems
	}
	// Say what the live page has that the built one does not, such as a script
	// that the Content Security Policy will block.
	doc, err := html.ParseWithOptions(bytes.NewReader(got), html.ParseOptionEnableScripting(false))
	if err != nil {
		return problems
	}
	page := &checker{opts: c.opts, base: c.base, files: c.files, ids: c.ids}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode {
			page.checkElement(name, n)
			if n.Data == "script" {
				page.report(name, "<script> %s", describeTag(n))
			}
		}
	}
	for _, p := range page.problems {
		report("%s", strings.TrimPrefix(p, name+": "))
	}
	return problems
}

// minHSTS is the shortest Strict-Transport-Security max-age accepted: about
// six months, Cloudflare's own default for HSTS.
const minHSTS = 15552000

var hstsMaxAge = regexp.MustCompile(`(?i)(?:^|;)\s*max-age\s*=\s*"?(\d+)"?\s*(?:;|$)`)

// checkHSTS accepts any single Strict-Transport-Security header, from _headers
// or from Cloudflare, whose max-age is at least minHSTS.
func checkHSTS(values []string) string {
	switch len(values) {
	case 0:
		return "no Strict-Transport-Security header"
	case 1:
	default:
		return fmt.Sprintf("%d Strict-Transport-Security headers: browsers use only the first", len(values))
	}
	m := hstsMaxAge.FindStringSubmatch(values[0])
	if m == nil {
		return fmt.Sprintf("Strict-Transport-Security header %q has no max-age", values[0])
	}
	if age, err := strconv.Atoi(m[1]); err != nil || age < minHSTS {
		return fmt.Sprintf("Strict-Transport-Security max-age is %s, want at least %d", m[1], minHSTS)
	}
	return ""
}

func describeTag(n *html.Node) string {
	var attrs []string
	for _, a := range n.Attr {
		if a.Key == "src" || a.Key == "type" {
			attrs = append(attrs, fmt.Sprintf("%s=%q", a.Key, a.Val))
		}
	}
	if len(attrs) == 0 {
		return "(inline)"
	}
	return strings.Join(attrs, " ")
}

// headerRule is one rule from a Cloudflare _headers file.
type headerRule struct {
	pattern *regexp.Regexp
	set     [][2]string // header name and value, in order
	detach  []string    // header names removed with "! Name"
}

// readHeaderRules reads the subset of the _headers format that this site uses:
// path patterns with "*" splats and ":name" placeholders, "Name: value" lines
// and "! Name" lines.
func readHeaderRules(file string) ([]headerRule, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var rules []headerRule
	for i, line := range strings.Split(string(b), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case trimmed == line:
			rules = append(rules, headerRule{pattern: compilePattern(trimmed)})
		case len(rules) == 0:
			return nil, fmt.Errorf("%s:%d: header before any path", file, i+1)
		case strings.HasPrefix(trimmed, "!"):
			r := &rules[len(rules)-1]
			r.detach = append(r.detach, strings.TrimSpace(trimmed[1:]))
		default:
			name, value, ok := strings.Cut(trimmed, ":")
			if !ok {
				return nil, fmt.Errorf("%s:%d: expected Name: value", file, i+1)
			}
			r := &rules[len(rules)-1]
			r.set = append(r.set, [2]string{strings.TrimSpace(name), strings.TrimSpace(value)})
		}
	}
	return rules, nil
}

var placeholder = regexp.MustCompile(`:[A-Za-z]\w*`)

func compilePattern(p string) *regexp.Regexp {
	if u, err := url.Parse(p); err == nil && u.Host != "" {
		p = u.Path // the site has one host
	}
	var b strings.Builder
	b.WriteString("^")
	for i, part := range strings.Split(p, "*") {
		if i > 0 {
			b.WriteString(".*")
		}
		quoted := regexp.QuoteMeta(part)
		b.WriteString(placeholder.ReplaceAllString(quoted, "[^/]+"))
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

type header struct{ name, value string }

// expectedHeaders combines every rule that matches urlPath, as Cloudflare does:
// values for the same header are joined with ", ".
func expectedHeaders(rules []headerRule, urlPath string) []header {
	var names []string
	values := map[string][]string{}
	for _, r := range rules {
		if !r.pattern.MatchString(urlPath) {
			continue
		}
		for _, d := range r.detach {
			delete(values, http.CanonicalHeaderKey(d))
		}
		for _, kv := range r.set {
			k := http.CanonicalHeaderKey(kv[0])
			if !slices.Contains(names, k) {
				names = append(names, k)
			}
			values[k] = append(values[k], kv[1])
		}
	}
	var hs []header
	for _, k := range names {
		if v, ok := values[k]; ok {
			hs = append(hs, header{k, strings.Join(v, ", ")})
		}
	}
	return hs
}

// checkLiveUntil repeats CheckLive until it passes or wait has passed, because
// a new deployment can take a little while to reach every Cloudflare location.
func checkLiveUntil(opts Options, wait, interval time.Duration) ([]string, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		// A redirect is a problem to report, not to follow.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	deadline := time.Now().Add(wait)
	for {
		problems, err := CheckLive(opts, client)
		if err != nil || len(problems) == 0 || time.Now().Add(interval).After(deadline) {
			return problems, err
		}
		fmt.Fprintf(os.Stderr, "sitecheck: %d problems on the live site, trying again in %s\n", len(problems), interval)
		time.Sleep(interval)
	}
}
