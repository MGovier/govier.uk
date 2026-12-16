package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testCSP = "default-src 'none'"

// liveSite serves opts.PublicDir the way Cloudflare does, after edit has had
// the chance to change each response.
func liveSite(t *testing.T, opts *Options, edit func(w http.ResponseWriter, r *http.Request, body []byte) []byte) *http.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" || strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		status := http.StatusOK
		body, err := os.ReadFile(filepath.Join(opts.PublicDir, filepath.FromSlash(name)))
		if err != nil {
			status = http.StatusNotFound
			body, _ = os.ReadFile(filepath.Join(opts.PublicDir, "404.html"))
		}
		w.Header().Set("Content-Security-Policy", testCSP)
		w.Header().Set("Strict-Transport-Security", "max-age=15552000; includeSubDomains; preload")
		if edit != nil {
			body = edit(w, r, body)
		}
		if w.Header().Get("Location") != "" {
			status = http.StatusFound
		}
		w.WriteHeader(status)
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	opts.BaseURL = srv.URL + "/"
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

func checkLive(t *testing.T, opts Options, client *http.Client) []string {
	t.Helper()
	problems, err := CheckLive(opts, client)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func TestLiveMatches(t *testing.T) {
	opts := validSite(t)
	client := liveSite(t, &opts, nil)
	if got := checkLive(t, opts, client); len(got) != 0 {
		t.Errorf("unexpected problems: %q", got)
	}
}

func TestLiveSendsBrowserHeaders(t *testing.T) {
	opts := validSite(t)
	client := liveSite(t, &opts, func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
		if !strings.Contains(r.UserAgent(), "Firefox") || !strings.Contains(r.Header.Get("Accept"), "text/html") {
			t.Errorf("%s requested without browser headers", r.URL.Path)
		}
		return body
	})
	checkLive(t, opts, client)
}

func TestLiveProblems(t *testing.T) {
	beacon := `<script defer src="https://static.cloudflareinsights.com/beacon.min.js"></script>`
	for name, tc := range map[string]struct {
		edit func(w http.ResponseWriter, r *http.Request, body []byte) []byte
		want []string
	}{
		"injected analytics": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path != "/" {
					return body
				}
				return []byte(strings.Replace(string(body), "</body>", beacon+"</body>", 1))
			},
			want: []string{
				"/: differs from the build in index.html",
				`/: resource from outside the site: "https://static.cloudflareinsights.com/beacon.min.js"`,
				`/: <script> src="https://static.cloudflareinsights.com/beacon.min.js"`,
			},
		},
		"inline script": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path != "/posts/a/" {
					return body
				}
				return []byte(strings.Replace(string(body), "</body>", "<script>x()</script></body>", 1))
			},
			want: []string{
				"/posts/a/: differs from the build in posts/a/index.html",
				"/posts/a/: inline <script>",
				"/posts/a/: <script> (inline)",
			},
		},
		"changed stylesheet": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/css/site.css" {
					return []byte("body{}")
				}
				return body
			},
			want: []string{"/css/site.css: differs from the build in css/site.css"},
		},
		"missing header": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/img.png" {
					w.Header().Del("Content-Security-Policy")
				}
				return body
			},
			want: []string{"/img.png: no Content-Security-Policy header"},
		},
		"overridden header": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/" {
					w.Header().Set("Content-Security-Policy", "default-src *")
				}
				return body
			},
			want: []string{`/: Content-Security-Policy header is "default-src *", want "default-src 'none'"`},
		},
		"short HSTS": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/" {
					w.Header().Set("Strict-Transport-Security", "max-age=86400")
				}
				return body
			},
			want: []string{"/: Strict-Transport-Security max-age is 86400, want at least 15552000"},
		},
		"no HSTS": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/img.png" {
					w.Header().Del("Strict-Transport-Security")
				}
				return body
			},
			want: []string{"/img.png: no Strict-Transport-Security header"},
		},
		"redirect": {
			edit: func(w http.ResponseWriter, r *http.Request, body []byte) []byte {
				if r.URL.Path == "/index.xml" {
					w.Header().Set("Location", "/elsewhere")
				}
				return body
			},
			want: []string{"/index.xml: status 302, want 200"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			opts := validSite(t)
			client := liveSite(t, &opts, tc.edit)
			got := checkLive(t, opts, client)
			for i := range got {
				got[i] = strings.TrimPrefix(got[i], strings.TrimSuffix(opts.BaseURL, "/"))
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestLiveMissingPageFound(t *testing.T) {
	opts := validSite(t)
	writeFile(t, opts.PublicDir, "sitecheck-missing-page/index.html", page(``))
	client := liveSite(t, &opts, nil)
	got := checkLive(t, opts, client)
	want := opts.BaseURL + "sitecheck-missing-page/: status 200, want 404"
	if !slices.Contains(got, want) {
		t.Errorf("got %q, want it to include %q", got, want)
	}
}

func TestHSTSDiffersFromHeadersFile(t *testing.T) {
	opts := validSite(t)
	writeFile(t, opts.PublicDir, "_headers", "/*\n  Content-Security-Policy: "+testCSP+"\n  Strict-Transport-Security: max-age=31536000\n")
	client := liveSite(t, &opts, nil) // serves Cloudflare's six-month value
	if got := checkLive(t, opts, client); len(got) != 0 {
		t.Errorf("unexpected problems: %q", got)
	}
}

func TestCheckHSTS(t *testing.T) {
	for _, tc := range []struct {
		values []string
		ok     bool
	}{
		{[]string{"max-age=31536000"}, true},
		{[]string{"max-age=15552000; includeSubDomains; preload"}, true},
		{[]string{`includeSubDomains; Max-Age="63072000"`}, true},
		{[]string{"max-age=15551999"}, false},
		{[]string{"max-age=0"}, false},
		{[]string{"includeSubDomains"}, false},
		{[]string{"x-max-age=31536000"}, false},
		{[]string{"max-age=31536000", "max-age=31536000"}, false},
		{nil, false},
	} {
		if got := checkHSTS(tc.values) == ""; got != tc.ok {
			t.Errorf("%q: ok = %v, want %v", tc.values, got, tc.ok)
		}
	}
}

func TestExpectedHeaders(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "_headers", strings.Join([]string{
		"# comment",
		"/*",
		"  Content-Security-Policy: default-src 'none'",
		"  X-Robots-Tag: noindex",
		"  Link: </a.css>; rel=preload",
		"",
		"/posts/:slug/",
		"  ! X-Robots-Tag",
		"  Link: </b.css>; rel=preload",
		"https://govier.uk/demo/*",
		"  Content-Security-Policy: script-src 'self'",
	}, "\n"))
	rules, err := readHeaderRules(filepath.Join(dir, "_headers"))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]header{
		"/": {
			{"Content-Security-Policy", "default-src 'none'"},
			{"X-Robots-Tag", "noindex"},
			{"Link", "</a.css>; rel=preload"},
		},
		"/posts/a/": {
			{"Content-Security-Policy", "default-src 'none'"},
			{"Link", "</a.css>; rel=preload, </b.css>; rel=preload"},
		},
		"/posts/a/b/": {
			{"Content-Security-Policy", "default-src 'none'"},
			{"X-Robots-Tag", "noindex"},
			{"Link", "</a.css>; rel=preload"},
		},
		"/demo/x": {
			{"Content-Security-Policy", "default-src 'none', script-src 'self'"},
			{"X-Robots-Tag", "noindex"},
			{"Link", "</a.css>; rel=preload"},
		},
	} {
		if got := expectedHeaders(rules, path); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
}

func TestReadHeaderRulesErrors(t *testing.T) {
	for name, body := range map[string]string{
		"header first": "  X-A: b\n",
		"no colon":     "/*\n  X-A b\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "_headers", body)
			if _, err := readHeaderRules(filepath.Join(dir, "_headers")); err == nil {
				t.Error("no error")
			}
		})
	}
}
