//go:build darwin || windows

package main

import (
	"testing"

	"local/phonemic/internal/update"
)

func TestDesktopUpdateLabels(t *testing.T) {
	for _, zh := range []bool{false, true} {
		next := update.State{Phase: "available", Latest: "1.5.2"}
		if r := updateLabel(next, zh, true); !r.Disabled || r.Offer {
			t.Fatal("offered installation during capture")
		}
		if r := updateLabel(next, zh, false); !r.Offer || r.Disabled || r.Hint == "" {
			t.Fatal("no installation action")
		}
		for _, phase := range []string{"checking", "downloading", "staged", "installing"} {
			if !updateLabel(update.State{Phase: phase}, zh, false).Disabled {
				t.Fatal("duplicate click during", phase)
			}
		}
		if !updateLabel(update.State{Phase: "done"}, zh, false).Done {
			t.Fatal("no handoff after update")
		}
	}
}
