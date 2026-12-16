package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestMT17RealEntry(t *testing.T) {
	bin := mt11BuildCLI(t)
	log := mt13InstallCountingFakes(t)
	defer mt13AssertNoForbiddenCalls(t, log)
	for _, tc := range []struct{ name, authority, status, record, want string }{
		{"valid", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: V3-P001\nStatus: IN_PROGRESS", ""},
		{"unknown", "UNKNOWN", "IN_PROGRESS", "Package: V3-P001", "authority unknown"},
		{"completed", "ARMED_AUTONOMOUS", "COMPLETE", "Package: V3-P001\nStatus: IN_PROGRESS", "CURRENT"},
		{"record completed", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: V3-P001\nStatus: COMPLETE", "CURRENT"},
		{"missing roadmap", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: V3-P001", "missing required context reference roadmap"},
		{"blocked", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: V3-P001\nStatus: BLOCKED", "CURRENT"},
		{"foreign", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: OTHER", "foreign package"},
		{"gate", "ARMED_AUTONOMOUS", "IN_PROGRESS", "Package: V3-P001\n## Gates\n- [ ] hold", "CURRENT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := mt11FixtureRepo(t, tc.authority, true)
			mt11WriteFile(t, root, "workflow/v3/state.md", strings.Replace(mt11State(tc.authority), "Status: IN_PROGRESS", "Status: "+tc.status, 1))
			mt11WriteFile(t, root, "workflow/v3/tasks/MT11-TASK.md", tc.record+"\n")
			mt11WriteFile(t, root, "workflow/v3/tasks/R1.md", "Status: PROMOTED\nPackage: V3-P001\n")
			if tc.name == "missing roadmap" {
				mt11RunGit(t, root, "rm", "planning/V3-RUNTIME-FIRST-ROADMAP.md")
			}
			mt11RunGit(t, root, "add", ".")
			mt11RunGit(t, root, "commit", "-m", "MT17 control")
			mt11RunGit(t, root, "push")
			args := []string{"-attempt-id", "MT17", "-writer-id", "offline"}
			out, _, exit := mt11RunCLI(t, bin, root, args...)
			p := mt11ParsePacket(t, out)
			trace := mt11InstallWrappers(t)
			cmd := exec.Command(bin, append(args, "-repository", "tamzrod/operation_cwal")...)
			cmd.Dir = root
			b, err := cmd.CombinedOutput()
			if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 1 {
				t.Fatalf("unexpected exit %v %s", err, b)
			}
			mt11AssertSingleInitialization(t, trace, root)
			s := string(b)
			if tc.want != "" {
				if exit != 1 || p.Status != "BLOCKED" || !strings.Contains(p.Reason, tc.want) || !strings.Contains(s, tc.want) || strings.Contains(s, "Phase 2:") {
					t.Fatalf("packet %d %s runtime %s", exit, out, s)
				}
			} else if exit != 0 || p.Status != "READY" || p.NextTask != "R1" || !strings.Contains(s, "no managed session registered in controller state") || !strings.Contains(s, "Phase 4: Execute microtask") {
				t.Fatalf("packet %d %s runtime %s", exit, out, s)
			}
		})
	}
}
