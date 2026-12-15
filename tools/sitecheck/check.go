package main

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Options says what to check.
type Options struct {
	PublicDir  string // the built site
	ContentDir string // the Markdown it was built from
	BaseURL    string // for example "https://govier.uk/"
	Now        time.Time
}

type checker struct {
	opts     Options
	base     *url.URL
	files    map[string]bool            // published files, slash-separated
	ids      map[string]map[string]bool // link targets in each HTML file
	problems []string
}

// Check returns one message per problem, each starting with the file path.
func Check(opts Options) ([]string, error) {
	base, err := url.Parse(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	c := &checker{opts: opts, base: base, files: map[string]bool{}, ids: map[string]map[string]bool{}}

	names, err := listFiles(opts.PublicDir)
	if err != nil {
		return nil, err
	}
	docs := map[string]*html.Node{}
	for _, name := range names {
		c.files[name] = true
		if path.Ext(name) == ".html" {
			if docs[name], err = parseHTML(filepath.Join(opts.PublicDir, name)); err != nil {
				return nil, err
			}
			c.ids[name] = linkTargets(docs[name])
		}
	}

	for _, name := range []string{"index.html", "404.html", "index.xml", "sitemap.xml", "_headers"} {
		if !c.files[name] {
			c.report(name, "missing")
		}
	}
	for _, name := range names {
		switch {
		case docs[name] != nil:
			for n := range docs[name].Descendants() {
				if n.Type == html.ElementNode {
					c.checkElement(name, n)
				}
			}
		case path.Ext(name) == ".css":
			err = c.checkCSS(name)
		case name == "_headers":
			err = c.checkHeaders(name)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := c.checkContent(); err != nil {
		return nil, err
	}
	return c.problems, nil
}

func (c *checker) report(file, format string, args ...any) {
	c.problems = append(c.problems, file+": "+fmt.Sprintf(format, args...))
}

func listFiles(dir string) ([]string, error) {
	var names []string
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, name)
		}
		return err
	})
	return names, err
}

func parseHTML(file string) (*html.Node, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// With scripting off, the contents of <noscript> are parsed as elements.
	return html.ParseWithOptions(f, html.ParseOptionEnableScripting(false))
}

func linkTargets(doc *html.Node) map[string]bool {
	ids := map[string]bool{}
	for n := range doc.Descendants() {
		for _, a := range n.Attr {
			if a.Key == "id" || (n.Data == "a" && a.Key == "name") {
				ids[a.Val] = true
			}
		}
	}
	return ids
}

// resourceRels are the <link> types that make the browser contact the target.
var resourceRels = []string{
	"stylesheet", "icon", "apple-touch-icon", "mask-icon", "manifest",
	"preload", "modulepreload", "prefetch", "preconnect", "dns-prefetch",
}

func (c *checker) checkElement(file string, n *html.Node) {
	attr := func(key string) (string, bool) {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val, true
			}
		}
		return "", false
	}

	switch n.Data {
	case "style":
		c.report(file, "inline <style>")
	case "script":
		if _, ok := attr("src"); !ok {
			c.report(file, "inline <script>")
		}
	case "base":
		c.report(file, "<base> is not allowed")
	}

	for _, a := range n.Attr {
		switch {
		case a.Key == "style":
			c.report(file, "style attribute on <%s>", n.Data)
		case strings.HasPrefix(a.Key, "on"):
			c.report(file, "%s attribute on <%s>", a.Key, n.Data)
		case a.Key == "href":
			resource := n.Data != "a" && n.Data != "area"
			if n.Data == "link" {
				rel, _ := attr("rel")
				resource = slices.ContainsFunc(strings.Fields(strings.ToLower(rel)), func(r string) bool {
					return slices.Contains(resourceRels, r)
				})
			}
			c.checkURL(file, a.Val, resource)
		case a.Key == "src" || a.Key == "poster" || (a.Key == "data" && n.Data == "object"):
			c.checkURL(file, a.Val, true)
		case a.Key == "srcset" || a.Key == "imagesrcset":
			for candidate := range strings.SplitSeq(a.Val, ",") {
				if fields := strings.Fields(candidate); len(fields) > 0 {
					c.checkURL(file, fields[0], true)
				}
			}
		}
	}
}

// checkURL checks a URL found in file. Links may leave the site; resources,
// which the browser loads by itself, may not.
func (c *checker) checkURL(file, raw string, resource bool) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		c.report(file, "invalid URL %q", raw)
		return
	}
	page := &url.URL{Path: strings.TrimSuffix(file, "index.html")}
	u := c.base.ResolveReference(page).ResolveReference(ref)

	if u.Scheme == "javascript" {
		c.report(file, "javascript URL %q", raw)
		return
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host != c.base.Host {
		if resource {
			c.report(file, "resource from outside the site: %q", raw)
		}
		return
	}

	target := strings.TrimPrefix(path.Clean("/"+u.Path), "/")
	if !c.files[target] || strings.HasSuffix(u.Path, "/") {
		target = path.Join(target, "index.html")
	}
	if !c.files[target] {
		c.report(file, "broken link %q", raw)
		return
	}
	// "#top" scrolls to the top of any page, with or without a matching id.
	if ids := c.ids[target]; ids != nil && u.Fragment != "" && u.Fragment != "top" && !ids[u.Fragment] {
		c.report(file, "no element with the id in %q", raw)
	}
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssURL     = regexp.MustCompile(`(?i)(?:url\(|@import)\s*(?:"([^"]*)"|'([^']*)')|url\(\s*([^"'\s)]+)`)
)

func (c *checker) checkCSS(name string) error {
	b, err := os.ReadFile(filepath.Join(c.opts.PublicDir, name))
	if err != nil {
		return err
	}
	for _, m := range cssURL.FindAllStringSubmatch(cssComment.ReplaceAllString(string(b), ""), -1) {
		c.checkURL(name, m[1]+m[2]+m[3], true)
	}
	return nil
}

func (c *checker) checkHeaders(name string) error {
	b, err := os.ReadFile(filepath.Join(c.opts.PublicDir, name))
	if err != nil {
		return err
	}
	hasCSP := false
	for line := range strings.Lines(strings.ToLower(string(b))) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		hasCSP = hasCSP || strings.HasPrefix(line, "content-security-policy:")
		// Quoted, so that 'wasm-unsafe-eval' can be allowed for a single demo.
		for _, unsafe := range []string{"'unsafe-inline'", "'unsafe-eval'"} {
			if strings.Contains(line, unsafe) {
				c.report(name, "policy allows %s", unsafe)
			}
		}
	}
	if !hasCSP {
		c.report(name, "no Content-Security-Policy")
	}
	return nil
}

var (
	frontMatterKey = regexp.MustCompile(`^["']?(\w+)["']?\s*:\s*(.*)$`)
	contentName    = regexp.MustCompile(`^[a-z0-9/_-]+$`)
)

// checkContent confirms that unpublished Markdown has no page in the output.
func (c *checker) checkContent() error {
	names, err := listFiles(c.opts.ContentDir)
	if err != nil {
		return err
	}
	for _, name := range names {
		dir, file := path.Split(name)
		if path.Ext(name) != ".md" {
			continue
		}
		if file != "index.md" && slices.Contains(names, dir+"index.md") {
			continue // a file beside a post, not a page
		}
		b, err := os.ReadFile(filepath.Join(c.opts.ContentDir, name))
		if err != nil {
			return err
		}
		c.checkSource(name, string(b))
	}
	return nil
}

func (c *checker) checkSource(name, source string) {
	page := strings.TrimSuffix(name, ".md")
	if !contentName.MatchString(page) {
		c.report(name, "use only a-z, 0-9, - and _ in names, so the address is predictable")
		return
	}
	if base := path.Base(page); base == "index" || base == "_index" {
		page = path.Dir(page)
	}
	published := c.files[path.Join(page, "index.html")]

	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	end := slices.Index(lines[1:], "---")
	if lines[0] != "---" || end < 0 {
		c.report(name, "front matter must be YAML between --- lines")
		return
	}
	hasTitle, hasDate := false, false
	for _, line := range lines[1 : end+1] {
		m := frontMatterKey.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := strings.ToLower(m[1])
		value, _, _ := strings.Cut(m[2], " #")
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch key {
		case "title":
			hasTitle = value != ""
		case "slug", "url":
			c.report(name, "%s is not allowed: the directory name sets the address", key)
		case "draft":
			if published && value != "false" {
				c.report(name, "draft is published")
			}
		case "date", "publishdate", "pubdate", "published":
			hasDate = true
			date, err := parseDate(value)
			if err != nil {
				c.report(name, "cannot read %s %q: use YYYY-MM-DD", key, value)
			} else if published && date.After(c.opts.Now) {
				c.report(name, "published before its %s, %s", key, value)
			}
		}
	}
	if published && strings.HasPrefix(name, "posts/") && path.Base(name) != "_index.md" {
		if !hasTitle {
			c.report(name, "post has no title")
		}
		if !hasDate {
			c.report(name, "post has no date")
		}
	}
}

func parseDate(value string) (time.Time, error) {
	if date, err := time.Parse(time.DateOnly, value); err == nil {
		return date, nil
	}
	return time.Parse(time.RFC3339, value)
}
