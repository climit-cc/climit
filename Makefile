M := .cache/makes
R := https://github.com/makeplus/makes
$(shell test -d $M || git clone -q $R $M)

include $(M)/init.mk
include $(M)/go.mk
include $(M)/clean.mk
include $(M)/shell.mk

test: $(GO)
	go test ./...
