.PHONY: hugo build serve test

hugo:
	tools/install-hugo.sh

build:
	.bin/hugo build --environment production --cleanDestinationDir --gc --minify --panicOnWarning

serve:
	.bin/hugo server --buildDrafts --buildFuture

test:
	go -C tools/sitecheck test -count=1 ./...
