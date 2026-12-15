// Command sitecheck fails if the built site breaks our security or publishing
// rules. Run it with `make check`.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	publicDir := flag.String("public", "public", "directory containing the built site")
	contentDir := flag.String("content", "content", "directory containing the Markdown source")
	flag.Parse()

	problems, err := Check(Options{
		PublicDir:  *publicDir,
		ContentDir: *contentDir,
		BaseURL:    "https://govier.uk/",
		Now:        time.Now(),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sitecheck:", err)
		os.Exit(1)
	}
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}
