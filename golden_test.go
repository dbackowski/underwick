//go:build !js

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
)

const goldenFile = "testdata/golden.json"

// golden is a recorded run and the state its replay should end in.
type golden struct {
	saved
	Want string // its fingerprint
}

// replay plays the run again, or returns nil if its class is gone.
func (g golden) replay() *World {
	i := slices.IndexFunc(classes, func(c *Class) bool { return c.Name == g.Class })
	if i < 0 {
		return nil
	}
	return replay(g.Seed, classes[i], g.Actions)
}

// strayed lists the classes whose recorded runs no longer replay to where they ended.
func strayed(gs []golden) (names []string) {
	for _, g := range gs {
		if w := g.replay(); w == nil || fingerprint(w) != g.Want {
			names = append(names, g.Class)
		}
	}
	return names
}

// TestGolden replays recorded runs, to catch a change to the rules that forgot to bump saveVersion. It
// replays actions rather than having the bots play, so that changing a bot doesn't fail it. It only sees
// the rules those runs met: passing doesn't prove a change needs no bump.
//
// UNDERWICK_GOLDEN=1 records the runs anew, for after a bump.
func TestGolden(t *testing.T) {
	var gs []golden
	data, err := os.ReadFile(goldenFile)
	if err == nil {
		err = json.Unmarshal(data, &gs)
	}
	recording := os.Getenv("UNDERWICK_GOLDEN") != ""
	if err != nil && !(recording && errors.Is(err, fs.ErrNotExist)) {
		t.Fatal(err)
	}
	bumped := slices.ContainsFunc(gs, func(g golden) bool { return g.Version != saveVersion })
	if bumped && !recording {
		t.Fatalf("saveVersion is now %d: record the runs anew with UNDERWICK_GOLDEN=1 go test -run Golden", saveVersion)
	}
	if !bumped { // recording without a bump must not paper over a change
		if names := strayed(gs); names != nil {
			t.Fatalf("saves of %v replay differently: bump saveVersion, then UNDERWICK_GOLDEN=1 go test -run Golden", names)
		}
	}
	if recording {
		recordGolden(t)
	} else if len(gs) != len(classes) {
		t.Fatalf("%d recorded runs for %d classes: UNDERWICK_GOLDEN=1 go test -run Golden", len(gs), len(classes))
	}
}

// recordGolden has the tactician play each class, and keeps the deepest run of each, which met the most rules.
func recordGolden(t *testing.T) {
	var out bytes.Buffer
	for i, c := range classes {
		var best *World
		for seed := range uint64(60) {
			w := NewGame(seed, c)
			for n := 0; n < 3000 && !w.Over; n++ {
				if !w.botItems() {
					w.Step(tactician(w))
				}
			}
			if best == nil || w.Depth > best.Depth {
				best = w
			}
		}
		g := golden{saved: saved{saveVersion, best.seed, c.Name, best.Actions}, Want: fingerprint(best)}
		if names := strayed([]golden{g}); names != nil {
			t.Fatalf("the %s's run doesn't replay to where it ended", c.Name)
		}
		line, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString([]string{"[\n", ",\n"}[min(i, 1)]) // a run a line, to keep diffs readable
		out.Write(line)
		t.Logf("%s: floor %d, %d actions", c.Name, best.Depth, len(best.Actions))
	}
	out.WriteString("\n]\n")
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goldenFile, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
