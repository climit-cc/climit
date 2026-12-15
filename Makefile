M := .cache/makes
R := https://github.com/makeplus/makes
$(shell test -d $M || git clone -q $R $M)

include $(M)/init.mk
include $(M)/gh.mk
include $(M)/go.mk
include $(M)/node.mk
include $(M)/clean.mk
include $(M)/shell.mk

MAKES-CLEAN := .text.yaml

test: $(GO)
	go test ./...

example-run: $(GO)
	mkdir -p .cache/examples
	GOWORK=off go build -o .cache/examples/text ./examples/text/cmd
	.cache/examples/text --tui

WEB-CACHE := .cache/web
SITE-DIR := .cache/website/site
PAGES_REMOTE ?= origin

$(WEB-CACHE)/node_modules/.package-lock.json: web/package.json web/package-lock.json | $(NODE)
	mkdir -p $(WEB-CACHE)
	cp web/package.json web/package-lock.json $(WEB-CACHE)/
	npm ci --prefix $(WEB-CACHE) --ignore-scripts

example-web: $(GO) $(NODE) $(WEB-CACHE)/node_modules/.package-lock.json
	GOWORK=off CGO_ENABLED=0 node web/build-cli.mjs \
	  examples/text/web examples/text/climit.yaml

example-serve: example-web
	WEB_SITE_DIR=$(WEB-CACHE)/site node web/serve.mjs

site: example-web
	node web/stage-site.mjs $(WEB-CACHE)/site $(SITE-DIR)

serve: site
	WEB_SITE_DIR=$(SITE-DIR) node web/serve.mjs

publish: site
	PAGES_REMOTE=$(PAGES_REMOTE) PAGES_SUBPATH=tui \
	  node web/publish.mjs $(SITE-DIR)

release: export CLIMIT_RELEASE_VERSION = $(or $(v),$(VERSION))
release: export CLIMIT_RELEASE_ALLOW_BRANCH = $(a)
release: export CLIMIT_RELEASE_DRY_RUN = $(d)
release: $(if $(filter 1,$(d)),,$(GO) $(GH))
	bash util/release "$(GO)" "$(GH)"

release-check: export CLIMIT_RELEASE_VERSION = $(v)
release-check: $(GO)
	bash util/release-check "$(GO)"
