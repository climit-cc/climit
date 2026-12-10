// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "testing"

func TestNoticeFade(t *testing.T) {
	var notice Notice
	notice.Show("Copied")
	old := NoticeTick(notice.generation)
	notice.Show("Stacked")
	if cmd := notice.Advance(old); cmd != nil || notice.stage != 0 {
		t.Fatal("old timer advanced a newer notice")
	}
	current := NoticeTick(notice.generation)
	for stage := 1; stage <= 4; stage++ {
		cmd := notice.Advance(current)
		if notice.stage != stage || (cmd != nil) != (stage < 4) {
			t.Fatalf("unexpected transition at stage %d", stage)
		}
	}
	if notice.Text != "" {
		t.Fatal("notice did not clear")
	}
}
