package climit

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// The digest was captured from the Go layout before the YAMLScript port.
// It covers every rectangle, including hidden panes, in stable loop order.
func TestLayoutParity(t *testing.T) {
	h := sha256.New()
	for _, size := range [][2]int{{8, 4}, {40, 24}, {81, 29}, {163, 51}} {
		for count := 1; count <= 6; count++ {
			for _, mode := range []string{"columns", "rows", "grid", "stacked"} {
				for _, phone := range []string{"", "portrait", "landscape"} {
					for _, side := range []string{"", "help", "output"} {
						for mask := 0; mask < 4; mask++ {
							o := LayoutOptions{
								Width: size[0], Height: size[1], Count: count, Active: count - 1,
								Mode: mode, Phone: phone, Sidebar: side,
								Layover: mask&1 != 0, Maximized: mask&2 != 0,
								Focus: "output", WorkspaceFocus: "output",
								Split: .7, HelpWidth: 32,
							}
							fmt.Fprintln(h, Arrange(o))
						}
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "d851f0a7c53df6f97850ac2e19afcdfa76a961253710bfeac8002435ffbfdefc" {
		t.Fatal(got)
	}
}

func BenchmarkArrangeGrid(b *testing.B) {
	o := LayoutOptions{Width: 160, Height: 48, Count: 6, Mode: "grid"}
	for b.Loop() {
		Arrange(o)
	}
}
