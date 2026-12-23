// Package windowstest is a set of maintenance windows with a clock a
// test moves, for packages that hold work to windows.
package windowstest

import (
	"context"
	"sync"
	"time"

	"github.com/voxpupuli/enterprise-console/internal/classifier"
	"github.com/voxpupuli/enterprise-console/internal/windows"
)

// The fake's blackout, "freeze", is in force from noon to one o'clock.
var (
	Before = time.Date(2026, 12, 21, 11, 30, 0, 0, time.UTC)
	During = time.Date(2026, 12, 21, 12, 30, 0, 0, time.UTC)
	After  = time.Date(2026, 12, 21, 13, 30, 0, 0, time.UTC)
)

// Fake holds some nodes to one blackout. It is a source of snapshots, as
// *windows.Service is.
type Fake struct {
	mu     sync.Mutex
	nodes  []string
	now    time.Time
	covers string
	err    error
}

// New is a blackout over nodes, with the clock during it.
func New(nodes ...string) *Fake {
	return &Fake{nodes: nodes, now: During, covers: windows.CoversAll}
}

// At moves the clock.
func (f *Fake) At(t time.Time) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t
	return f
}

// PatchOnly limits the blackout to patch runs.
func (f *Fake) PatchOnly() *Fake { f.covers = windows.CoversPatch; return f }

// Fail makes windows impossible to read.
func (f *Fake) Fail(err error) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
	return f
}

// Snapshot implements orchestrator.WindowSource.
func (f *Fake) Snapshot(context.Context) (*windows.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	freeze := windows.Window{ID: 1, Name: "freeze", Kind: windows.KindBlackout, Covers: f.covers, Groups: []windows.GroupRef{{ID: 2}},
		TimeZone: "UTC", Recurrence: windows.Once, Date: "2026-12-21", StartTime: "12:00", DurationMinutes: 60}
	root := int64(1)
	return windows.NewSnapshot(f.now, []windows.Window{freeze}, classifier.NewTree([]classifier.Group{
		{ID: root, Name: "All Nodes", IsRoot: true}, {ID: 2, Name: "Frozen", ParentID: &root, Priority: 1, Pins: f.nodes},
	}), nil), nil
}
