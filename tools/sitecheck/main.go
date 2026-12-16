// Command sitecheck fails if the built site breaks our security or publishing
// rules. Run it with `make check`.
//
// With -live, it instead checks that the live site serves exactly that build,
// with the right headers. Run it with `make verify` after a deployment.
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
	live := flag.Bool("live", false, "compare the live site with the build instead")
	wait := flag.Duration("wait", 0, "with -live, how long to keep trying while the live site differs")
	flag.Parse()

	opts := Options{
		PublicDir:  *publicDir,
		ContentDir: *contentDir,
		BaseURL:    "https://govier.uk/",
		Now:        time.Now(),
	}
	var problems []string
	var err error
	if *live {
		problems, err = checkLiveUntil(opts, *wait, 15*time.Second)
	} else {
		problems, err = Check(opts)
	}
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
