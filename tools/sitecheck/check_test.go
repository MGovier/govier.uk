package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

// page wraps body in a document with an id to link to.
func page(body string) string {
	return `<!doctype html><html><head><title>T</title></head><body><h1 id="top">T</h1>` + body + `</body></html>`
}

// validSite creates matching public and content directories with no problems.
func validSite(t *testing.T) Options {
	t.Helper()
	root := t.TempDir()
	opts := Options{
		PublicDir:  filepath.Join(root, "public"),
		ContentDir: filepath.Join(root, "content"),
		BaseURL:    "https://govier.uk/",
		Now:        testNow,
	}
	for name, body := range map[string]string{
		"index.html":         page(`<a href="/posts/a/">A</a>`),
		"404.html":           page(``),
		"index.xml":          `<rss/>`,
		"sitemap.xml":        `<urlset/>`,
		"_headers":           "/*\n  Content-Security-Policy: default-src 'none'\n",
		"posts/a/index.html": page(``),
		"css/site.css":       `body { color: red; background: url(/img.png) }`,
		"img.png":            `x`,
	} {
		writeFile(t, opts.PublicDir, name, body)
	}
	writeFile(t, opts.ContentDir, "posts/a/index.md", post("A", past, "Hello."))
	return opts
}

func check(t *testing.T, opts Options) []string {
	t.Helper()
	problems, err := Check(opts)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func TestValidSite(t *testing.T) {
	if got := check(t, validSite(t)); len(got) != 0 {
		t.Errorf("unexpected problems: %q", got)
	}
}

func TestAllowedHTML(t *testing.T) {
	for name, body := range map[string]string{
		"external link":     `<a href="https://example.com/">x</a>`,
		"mailto":            `<a href="mailto:a@example.com">x</a>`,
		"relative link":     `<a href="../../img.png">x</a>`,
		"same-page id":      `<a href="#top">x</a>`,
		"page top":          `<a href="#">x</a>`,
		"query":             `<a href="/posts/a/?x=1">x</a>`,
		"fragment on page":  `<a href="/posts/a/#top">x</a>`,
		"own absolute URL":  `<a href="https://govier.uk/posts/a/">x</a>`,
		"local script":      `<script src="/img.png"></script>`,
		"local srcset":      `<img src="/img.png" srcset="/img.png 1x, /img.png 2x">`,
		"encoded path":      `<a href="/posts/%61/">x</a>`,
		"external link rel": `<link rel="me" href="https://example.com/me">`,
	} {
		t.Run(name, func(t *testing.T) {
			opts := validSite(t)
			writeFile(t, opts.PublicDir, "posts/a/index.html", page(body))
			if got := check(t, opts); len(got) != 0 {
				t.Errorf("unexpected problems: %q", got)
			}
		})
	}
}

func TestProblems(t *testing.T) {
	type change struct {
		name, file string
		apply      func(t *testing.T, opts Options)
	}
	remove := func(file string) change {
		return change{"missing " + file, file, func(t *testing.T, opts Options) {
			if err := os.Remove(filepath.Join(opts.PublicDir, file)); err != nil {
				t.Fatal(err)
			}
		}}
	}
	public := func(name, file, body string) change {
		return change{name, file, func(t *testing.T, opts Options) {
			writeFile(t, opts.PublicDir, file, body)
		}}
	}
	html := func(name, body string) change {
		return public(name, "posts/a/index.html", page(body))
	}
	source := func(name, frontMatter string) change {
		return change{name, "posts/a/index.md", func(t *testing.T, opts Options) {
			writeFile(t, opts.ContentDir, "posts/a/index.md", frontMatter)
		}}
	}
	const csp = "/*\n  Content-Security-Policy: default-src 'none'; script-src 'self' "

	for _, c := range []change{
		remove("index.html"), remove("404.html"), remove("index.xml"), remove("sitemap.xml"), remove("_headers"),

		public("no CSP", "_headers", "/*\n  X-Content-Type-Options: nosniff\n"),
		public("unsafe-inline", "_headers", csp+"'unsafe-inline'\n"),
		public("unsafe-eval", "_headers", csp+"'unsafe-eval'\n"),

		html("inline script", `<script>alert(1)</script>`),
		html("style element", `<style>p{}</style>`),
		html("style attribute", `<p style="color:red">x</p>`),
		html("event handler", `<p onclick="x()">x</p>`),
		html("javascript URL", `<a href="JavaScript:alert(1)">x</a>`),

		html("external script", `<script src="https://example.com/x.js"></script>`),
		html("protocol-relative script", `<script src="//example.com/x.js"></script>`),
		html("external image", `<img src="https://example.com/x.png">`),
		html("external srcset", `<img src="/img.png" srcset="/img.png 1x, https://example.com/x.png 2x">`),
		html("data image", `<img src="data:image/png;base64,AAAA">`),
		html("external iframe", `<iframe src="https://example.com/"></iframe>`),
		html("external video", `<video src="https://example.com/x.mp4"></video>`),
		html("external poster", `<video poster="https://example.com/x.png"></video>`),
		html("external stylesheet", `<link rel="stylesheet" href="https://example.com/x.css">`),
		html("external preload", `<link rel="preload" href="https://example.com/x.woff2">`),
		public("external CSS url", "css/site.css", `body { background: url("https://example.com/x.png") }`),
		public("external CSS import", "css/site.css", `@import "//example.com/x.css";`),

		html("missing page", `<a href="/posts/nope/">x</a>`),
		html("missing asset", `<img src="/nope.png">`),
		html("missing fragment", `<a href="/posts/a/#nope">x</a>`),
		html("missing own absolute URL", `<a href="https://govier.uk/nope/">x</a>`),

		source("published draft", post("A", past+"\ndraft: true", "x")),
		source("published future post", post("A", "date: 2026-06-02", "x")),
		source("TOML front matter", "+++\ntitle = 'A'\n+++\nx\n"),
		source("slug override", post("A", past+"\nslug: b", "x")),
		source("url override", post("A", past+"\nurl: /b/", "x")),
		source("future publish date", post("A", past+"\npublishDate: 2026-06-02", "x")),
		source("no date", "---\ntitle: A\n---\nx\n"),
		source("no title", "---\n"+past+"\n---\nx\n"),
		source("empty title", post("", past, "x")),
		source("unreadable date", post("A", "date: soonish", "x")),
		change{"unpredictable name", "posts/Bad Name/index.md", func(t *testing.T, opts Options) {
			writeFile(t, opts.ContentDir, "posts/Bad Name/index.md", post("B", past, "x"))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			opts := validSite(t)
			c.apply(t, opts)
			got := check(t, opts)
			if len(got) != 1 || !strings.HasPrefix(got[0], c.file+": ") {
				t.Errorf("got %q, want one problem starting %q", got, c.file+": ")
			}
		})
	}
}

func TestLinkToDraftFails(t *testing.T) {
	content := map[string]string{
		"posts/open/index.md":   post("Open", past, "See [this](/posts/secret/)."),
		"posts/secret/index.md": post("Secret", past+"\ndraft: true", "Hidden."),
	}
	contentDir := t.TempDir()
	for name, body := range content {
		writeFile(t, contentDir, name, body)
	}
	got := check(t, Options{
		PublicDir:  mustBuild(t, content),
		ContentDir: contentDir,
		BaseURL:    "https://govier.uk/",
		Now:        testNow,
	})
	want := "posts/open/index.html: "
	for _, problem := range got {
		if strings.HasPrefix(problem, want) && strings.Contains(problem, "/posts/secret/") {
			return
		}
	}
	t.Errorf("got %q, want a broken link from %s", got, want)
}
