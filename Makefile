M := .cache/makes
R := https://github.com/makeplus/makes
$(shell test -d $M || git clone -q $R $M)

include $(M)/init.mk
include $(M)/go.mk
include $(M)/clean.mk

MAKES-CLEAN += text .text.yaml

test: $(GO)
	go test ./...

example-text: $(GO)
	$(GO) build -o ./text ./examples/text/cmd

GLOAT-VERSION := 0.1.97
YAMLSCRIPT-VERSION := 0.3.9
include $(M)/gloat.mk
include $(M)/yamlscript.mk
include $(M)/shell.mk

YS-MODULES := layout panes forms settings commands session input feedback panels definition transfer dialogs view lifecycle
YS-WORK := $(abspath .cache/ys-generate)

generate: $(addprefix generate-, $(YS-MODULES))
generate-check: $(addprefix check-, $(YS-MODULES))

$(addprefix compile-, $(YS-MODULES)): compile-%: $(YS) $(GLOAT)
	mkdir -p $(YS-WORK)/$*/climit
	echo '(ns climit.$* (:require ys.v0))' > $(YS-WORK)/$*/climit/$*.clj
	echo '(ys.v0/init)' >> $(YS-WORK)/$*/climit/$*.clj
	$(YS) -c src/climit/$*.ys >> $(YS-WORK)/$*/climit/$*.clj
	env -u GOROOT $(GLOAT) --force --module github.com/climit-cc/climit \
	  -o $(YS-WORK)/$*/out/ $(YS-WORK)/$*/climit/$*.clj

$(addprefix check-, $(YS-MODULES)): check-%: compile-%
	diff -r internal/generated/$* $(YS-WORK)/$*/out/pkg/climit/$*

$(addprefix generate-, $(YS-MODULES)): generate-%: compile-%
	mkdir -p internal/generated/$*
	cp $(YS-WORK)/$*/out/pkg/climit/$*/*.go internal/generated/$*/
