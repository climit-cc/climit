M := .cache/makes
R := https://github.com/makeplus/makes
$(shell test -d $M || git clone -q $R $M)

include $(M)/init.mk
include $(M)/gh.mk
include $(M)/go.mk
include $(M)/clean.mk
include $(M)/shell.mk

test: $(GO)
	go test ./...

release: export CLIMIT_RELEASE_VERSION = $(or $(v),$(VERSION))
release: export CLIMIT_RELEASE_ALLOW_BRANCH = $(a)
release: export CLIMIT_RELEASE_DRY_RUN = $(d)
release: $(if $(filter 1,$(d)),,$(GO) $(GH))
	bash util/release "$(GO)" "$(GH)"

release-check: export CLIMIT_RELEASE_VERSION = $(v)
release-check: $(GO)
	bash util/release-check "$(GO)"
