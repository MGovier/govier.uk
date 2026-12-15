package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildSite builds this repository's site with the given content (paths are
// relative to content/) using the same flags as `make build`.
func buildSite(t *testing.T, content map[string]string) (publicDir, output string, err error) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	hugo := filepath.Join(root, ".bin", "hugo")
	if _, err := os.Stat(hugo); err != nil {
		t.Fatal("Hugo is not installed: run `make hugo`")
	}
	contentDir := t.TempDir()
	publicDir = filepath.Join(t.TempDir(), "public")
	for name, body := range content {
		writeFile(t, contentDir, name, body)
	}
	cmd := exec.Command(hugo, "build", "--source", root,
		"--contentDir", contentDir, "--destination", publicDir,
		"--environment", "production", "--cleanDestinationDir", "--gc", "--minify", "--panicOnWarning")
	out, err := cmd.CombinedOutput()
	return publicDir, string(out), err
}

func mustBuild(t *testing.T, content map[string]string) string {
	t.Helper()
	dir, out, err := buildSite(t, content)
	if err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	return dir
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertContains(t *testing.T, name, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%s does not contain %q:\n%s", name, want, got)
	}
}

func assertNotContains(t *testing.T, name, got, unwanted string) {
	t.Helper()
	if strings.Contains(got, unwanted) {
		t.Errorf("%s contains %q:\n%s", name, unwanted, got)
	}
}

// unquoted drops quotes, which the minifier keeps only where it must.
func unquoted(html string) string {
	return strings.ReplaceAll(html, `"`, "")
}

func post(title, extra, body string) string {
	return "---\ntitle: '" + title + "'\n" + extra + "\n---\n" + body + "\n"
}

const past = "date: 2026-01-02"

func firstPost() map[string]string {
	return map[string]string{"posts/first/index.md": post("First", past, "Hello.")}
}

func TestPostIsPublished(t *testing.T) {
	dir := mustBuild(t, firstPost())
	assertContains(t, "post", readFile(t, dir, "posts/first/index.html"), "Hello.")
	assertContains(t, "index.html", readFile(t, dir, "index.html"), "/posts/first/")
	assertContains(t, "index.xml", readFile(t, dir, "index.xml"), "First")
}

func TestStandardPagesExist(t *testing.T) {
	dir := mustBuild(t, firstPost())
	for _, name := range []string{"404.html", "sitemap.xml", "index.xml"} {
		readFile(t, dir, name)
	}
}

func TestNoPosts(t *testing.T) {
	dir := mustBuild(t, nil)
	assertContains(t, "index.html", readFile(t, dir, "index.html"), "No posts yet.")
}

func TestDraftAndFutureExcluded(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/secret/index.md": post("SecretDraft", past+"\ndraft: true", "Hidden."),
		"posts/later/index.md":  post("LaterPost", "date: 2999-01-01", "Hidden."),
	})
	for _, slug := range []string{"secret", "later"} {
		if _, err := os.Stat(filepath.Join(dir, "posts", slug)); !os.IsNotExist(err) {
			t.Errorf("posts/%s was published (stat error: %v)", slug, err)
		}
	}
	for _, name := range []string{"index.html", "index.xml"} {
		got := readFile(t, dir, name)
		assertNotContains(t, name, got, "SecretDraft")
		assertNotContains(t, name, got, "LaterPost")
	}
}

func TestTitleIsEscaped(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/odd/index.md": post(`<script>alert(1)</script> & "quotes"`, past, "Hello."),
	})
	for _, name := range []string{"posts/odd/index.html", "index.html", "index.xml"} {
		got := readFile(t, dir, name)
		assertContains(t, name, got, "alert(1)")
		assertNotContains(t, name, got, "<script>alert")
	}
}

func TestAlignedTableHasNoInlineStyle(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/table/index.md": post("Table", past, "| A | B | C |\n|:--|:-:|--:|\n| 1 | 2 | 3 |"),
	})
	got := readFile(t, dir, "posts/table/index.html")
	assertNotContains(t, "post", got, "style=")
	for _, class := range []string{"align-left", "align-center", "align-right"} {
		assertContains(t, "post", got, class)
	}
}

func TestHighlightUsesClasses(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/code/index.md": post("Code", past, "```go\nfunc main() {}\n```"),
	})
	got := readFile(t, dir, "posts/code/index.html")
	assertContains(t, "post", got, "chroma")
	assertNotContains(t, "post", got, "style=")
}

func TestRawHTMLFailsBuild(t *testing.T) {
	_, out, err := buildSite(t, map[string]string{
		"posts/raw/index.md": post("Raw", past, "Some <b>raw</b> HTML."),
	})
	if err == nil {
		t.Fatal("build succeeded with raw HTML in Markdown")
	}
	assertContains(t, "build output", strings.ToLower(out), "raw html")
}

func TestPageShell(t *testing.T) {
	dir := mustBuild(t, firstPost())
	home := unquoted(readFile(t, dir, "index.html"))
	for _, want := range []string{
		"href=#main", "id=main", "<nav", "href=/posts/", "href=/about/",
		"<footer", "href=/index.xml", "https://github.com/MGovier",
		"name=description", "rel=icon",
	} {
		assertContains(t, "index.html", home, want)
	}
	assertContains(t, "posts", readFile(t, dir, "posts/index.html"), "aria-current")
	assertNotContains(t, "index.html", home, "<script")
}

func TestHomeShowsNewestFivePosts(t *testing.T) {
	content := map[string]string{}
	for i := 1; i <= 6; i++ {
		content[fmt.Sprintf("posts/p%d/index.md", i)] =
			post(fmt.Sprintf("Post %d", i), fmt.Sprintf("date: 2026-01-0%d", i), "Hello.")
	}
	dir := mustBuild(t, content)
	home := readFile(t, dir, "index.html")
	assertContains(t, "index.html", home, "/posts/p6/")
	assertContains(t, "index.html", home, "/posts/p2/")
	assertNotContains(t, "index.html", home, "/posts/p1/")
	assertContains(t, "index.html", home, "All posts")
	assertContains(t, "posts", readFile(t, dir, "posts/index.html"), "/posts/p1/")
}

func TestHomeIntroduction(t *testing.T) {
	home := readFile(t, mustBuild(t, firstPost()), "index.html")
	assertContains(t, "index.html", home, "I build software people enjoy using.")
	assertContains(t, "index.html", home, "srcset")
	assertNotContains(t, "index.html", home, "All posts")
}

func TestDogWaitsAtEndOfPostAndOn404(t *testing.T) {
	dir := mustBuild(t, firstPost())
	got := readFile(t, dir, "posts/first/index.html")
	if strings.LastIndex(got, "/img/dog") < strings.Index(got, "Hello.") {
		t.Error("the dog is not after the post body")
	}
	notFound := readFile(t, dir, "404.html")
	assertContains(t, "404.html", notFound, "/img/dog")
	assertContains(t, "404.html", notFound, "Page not found")
}

func TestWideTableScrollsInsideItsOwnBox(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/table/index.md": post("Table", past, "| A | B |\n|---|---|\n| 1 | 2 |"),
	})
	assertContains(t, "post", readFile(t, dir, "posts/table/index.html"), "table-scroll")
}

func TestCodeHasDarkColours(t *testing.T) {
	dir := mustBuild(t, firstPost())
	files, err := filepath.Glob(filepath.Join(dir, "css", "*.css"))
	if err != nil || len(files) != 1 {
		t.Fatalf("stylesheets: %v, %v", files, err)
	}
	css := readFile(t, dir, "css/"+filepath.Base(files[0]))
	dark := strings.LastIndex(css, "prefers-color-scheme:dark")
	if dark < 0 || !strings.Contains(css[dark:], ".chroma") {
		t.Error("no dark code colours")
	}
}

func TestFeedListsOnlyPosts(t *testing.T) {
	content := firstPost()
	content["about.md"] = "---\ntitle: About\nlayout: about\n---\nAboutBody.\n"
	feed := readFile(t, mustBuild(t, content), "index.xml")
	assertContains(t, "index.xml", feed, "/posts/first/")
	assertNotContains(t, "index.xml", feed, "/about/")
}

func TestAboutShowsGlanceAndContact(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"about.md": "---\ntitle: About\nlayout: about\nglance:\n  - label: Background\n    value: Security\n---\nAboutBody.\n",
	})
	got := readFile(t, dir, "about/index.html")
	for _, want := range []string{"AboutBody.", "<dt", "Background", "Security", "contact", "github.com/MGovier"} {
		assertContains(t, "about", got, want)
	}
	assertNotContains(t, "about", got, "/img/dog")
}

func TestNumberedCodeIsNotATable(t *testing.T) {
	dir := mustBuild(t, map[string]string{
		"posts/code/index.md": post("Code", past, "```go {linenos=true}\nfunc main() {}\n```"),
	})
	// A table grows to fit its longest line, which makes the whole page scroll.
	assertNotContains(t, "post", readFile(t, dir, "posts/code/index.html"), "lntable")
}

func TestNoContactLinks(t *testing.T) {
	t.Setenv("HUGO_PARAMS_CONTACT", "[]")
	dir := mustBuild(t, firstPost())
	home := unquoted(readFile(t, dir, "index.html"))
	assertNotContains(t, "index.html", home, "github.com")
	assertNotContains(t, "index.html", home, "#contact")
}

// Safari stops announcing a list as a list once its markers are removed.
func TestUnmarkedListsKeepTheirRole(t *testing.T) {
	home := unquoted(readFile(t, mustBuild(t, firstPost()), "index.html"))
	for _, class := range []string{"trail", "principles", "contact"} {
		assertContains(t, "index.html", home, "class="+class+" role=list")
	}
}
