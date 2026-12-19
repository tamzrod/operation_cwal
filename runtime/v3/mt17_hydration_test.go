package v3

import (
	"context"
	"strings"
	"testing"
)

func TestMT17QueueParity(t *testing.T) {
	for _, want := range []string{"R1", ""} {
		t.Run("next="+want, func(t *testing.T) {
			root, _ := mt10FixtureRepo(t)
			t.Chdir(root)
			if want == "" {
				state, _, _ := strings.Cut(mt10State("ARMED_AUTONOMOUS"), "## Queued objectives")
				mt10WriteFile(t, root, "workflow/v3/state.md", state)
			}
			mt10WriteFile(t, root, "workflow/v3/tasks/R1.md", "Package: V3-P001\nStatus: PROMOTED\n")
			mt10RunGit(t, root, "add", "-A")
			mt10RunGit(t, root, "commit", "-m", "queue control")
			mt10RunGit(t, root, "push")
			cfg := mt10Config("offline")
			packet, err := Bootstrap(context.Background(), cfg)
			if err != nil || packet.Status != "READY" || packet.NextTask != want {
				t.Fatalf("packet %+v err %v", packet, err)
			}
			result, err := InitializeProduction(cfg)
			if err != nil {
				t.Fatal(err)
			}
			c := NewController(cfg.PackageID)
			if err := c.Reconcile(); err != nil {
				t.Fatal(err)
			}
			if err := c.ConsumeInitialization(result); err != nil {
				t.Fatal(err)
			}
			if c.State().Authority != AuthorityReadOnly {
				t.Fatal("expected read-only before authority check")
			}
			snap, err := HydrateControllerFromState(c, c.InitializationStateContent())
			if err != nil {
				t.Fatal(err)
			}
			if err := c.LoadCurrent(snap.CurrentTask); err != nil {
				t.Fatal(err)
			}
			if err := c.CheckAuthority(snap.Authority); err != nil {
				t.Fatal(err)
			}
			if err := c.ExecuteMicrotask(); err != nil {
				t.Fatal(err)
			}
			next, err := c.SelectNextTask()
			if err != nil || next != packet.NextTask {
				t.Fatalf("controller next %q packet next %q err %v", next, packet.NextTask, err)
			}
		})
	}
}
