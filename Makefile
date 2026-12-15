.PHONY: hugo build serve test check

hugo:
	tools/install-hugo.sh

build:
	.bin/hugo build --environment production --cleanDestinationDir --gc --minify --panicOnWarning

serve:
	.bin/hugo server --buildDrafts --buildFuture

test:
	go -C tools/sitecheck test -count=1 ./...

check: build
	go -C tools/sitecheck run . -public ../../public -content ../../content
