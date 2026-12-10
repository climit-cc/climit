// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

var changePanes = ys.Function("climit.panes", "pane-change")
var focusPanes = ys.Function("climit.panes", "focus-order")
var controlsPanes = ys.Function("climit.panes", "enabled-controls")

func enabledPaneControls(count, limit int) string {
	return controlsPanes(count, limit).(string)
}

func paneChange(key string, count, active, limit int) (int, []int) {
	v := changePanes(key, count, active, limit)
	if v == nil {
		return active, nil
	}
	slots := ys.Item(v, 1)
	order := make([]int, lang.Count(slots))
	for i := range order {
		order[i] = ys.Int(ys.Item(slots, i))
	}
	return ys.Int(ys.Item(v, 0)), order
}

func paneFocusOrder(count, active, limit int, phone, sidebar, modal, options bool) []Focus {
	v := focusPanes(count, active, limit, phone, sidebar, modal, options)
	targets := make([]Focus, lang.Count(v))
	for i := range targets {
		entry := ys.Item(v, i)
		targets[i] = Focus{Kind: ys.Item(entry, 0).(string), Slot: ys.Int(ys.Item(entry, 1))}
	}
	return targets
}
