package v3

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const learningTask = "V3-P001-RECURSIVE-LEARNING"

var learningID = regexp.MustCompile(`\bV3-ROAD-002-(L[0-9]+)-ATTEMPT-([1-9][0-9]*)\b`)

// LearningPublication checks an isolated candidate tree against its registration.
// The only derived fields are the number and record pointer. Neither an attempt
// nor a successor may be inferred from filenames or commit messages.
func LearningPublication(dir string, number int, registration, parent string) ([]byte, error) {
	if number <= 1 || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(registration) || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(parent) {
		return nil, fmt.Errorf("invalid publication identity")
	}
	files := map[string]string{}
	for _, name := range []string{"state.md", "registration.md", "tasks/" + learningTask + ".md", fmt.Sprintf("checkpoints/CP%d.md", number)} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		files[name] = string(data)
	}
	state, reg := files["state.md"], files["registration.md"]
	record := files[fmt.Sprintf("checkpoints/CP%d.md", number)]
	task := files["tasks/"+learningTask+".md"]
	// Field names must be unique, including when extra whitespace is used.
	var errs []string
	field := func(body, key string) string {
		matches := regexp.MustCompile(`(?m)^[ \t]*`+regexp.QuoteMeta(key)+`:[ \t]*(.*)$`).FindAllStringSubmatch(body, -1)
		if len(matches) != 1 {
			errs = append(errs, key)
			return ""
		}
		return strings.TrimSpace(matches[0][1])
	}
	cp := fmt.Sprintf("CP%d", number)
	prev := strconv.Itoa(number - 1)
	path := "workflow/v3/checkpoints/" + cp + ".md"
	oldPath := "workflow/v3/checkpoints/CP" + prev + ".md"
	if field(reg, "Checkpoint") != prev || field(reg, "Checkpoint record") != oldPath || field(state, "HEAD") != registration {
		return nil, fmt.Errorf("registration or checkpoint parent mismatch")
	}
	// V3-P002-M02: the expected package identity is the state record's own
	// unique non-empty declaration, never a hardcoded literal. The registration
	// must declare the same package; a missing, ambiguous or empty state
	// declaration fails closed here.
	expectedPackage := field(state, "Package ID")
	if expectedPackage == "" || learningTask != expectedPackage+"-RECURSIVE-LEARNING" {
		return nil, fmt.Errorf("learning task mismatch")
	}
	for _, body := range []string{reg, state} {
		if strings.Count(body, "## CURRENT\n") != 1 || field(body, "Task") != learningTask || field(body, "Task record") != "workflow/v3/tasks/"+learningTask+".md" {
			return nil, fmt.Errorf("learning task mismatch")
		}
	}
	if field(reg, "Package ID") != expectedPackage {
		return nil, fmt.Errorf("learning task mismatch")
	}
	if !strings.HasPrefix(record, "# "+cp+" ") || strings.Count(record, "\n# CP") != 0 || regexp.MustCompile(`(?m)^Checkpoint:`).MatchString(record) {
		return nil, fmt.Errorf("checkpoint title mismatch")
	}
	ids := learningID.FindAllStringSubmatch(record, -1)
	if len(ids) != 1 {
		return nil, fmt.Errorf("ambiguous checkpoint attempt")
	}
	id, lesson := ids[0][0], ids[0][1]
	registered := id + " registered locally at parent " + parent
	before, after := field(reg, "Attempt"), field(state, "Attempt")
	// The completed ledger either preserves the registered historical ledger
	// verbatim (legacy form) or compacts it into a pointer whose final entry is
	// the registered attempt verbatim plus completion evidence (compacted form,
	// L13). In both forms the final learning ID supplies the R10 ordinal and
	// the registration snapshot pins the full historical ledger immutably; the
	// existing single-ID, last-ID-wins and completion-count checks below keep
	// the pointer from smuggling or duplicating attempt identities.
	legacyPrefix := strings.TrimSuffix(before, ".") + " and completed at " + cp + " "
	compactedPrefix := registered + " before mutation and completed at " + cp + " "
	if !strings.HasSuffix(before, registered+" before mutation.") || strings.Count(before, id) != 1 ||
		(!strings.HasPrefix(after, legacyPrefix) && !strings.HasPrefix(after, compactedPrefix)) || strings.Count(after, id) != 1 ||
		!strings.Contains(record, "Attempt "+registered+" (registration commit "+registration+") before mutation, then completed.") ||
		!strings.HasPrefix(field(reg, "Microtask"), lesson+" ") {
		return nil, fmt.Errorf("completed attempt does not match registration")
	}
	ledgerIDs := learningID.FindAllString(after, -1)
	if strings.Count(after, "completed at "+cp+" ") != 1 || ledgerIDs[len(ledgerIDs)-1] != id {
		return nil, fmt.Errorf("conflicting completion evidence")
	}
	completed := lesson + " completed at " + cp + " (" + id + "):"
	if strings.Count(task, completed) != 1 || strings.Count(task, "completed at "+cp+" (") != 1 {
		return nil, fmt.Errorf("missing or conflicting task completion")
	}
	micro := field(state, "Microtask")
	next, _, _ := strings.Cut(micro, " ")
	if !regexp.MustCompile(`^L[0-9]+$`).MatchString(next) || next == lesson || !strings.HasPrefix(field(state, "Next action"), "Execute "+next+" ") {
		return nil, fmt.Errorf("successor mismatch")
	}
	for _, body := range []string{record, strings.SplitN(task, completed, 2)[1]} {
		if strings.Count(body, "Successor:") != 1 {
			return nil, fmt.Errorf("ambiguous successor")
		}
		successor := strings.TrimSpace(strings.SplitN(body, "Successor:", 2)[1])
		if successor != micro+"." && !strings.HasPrefix(successor, micro+" — ") && successor != micro {
			return nil, fmt.Errorf("successor evidence mismatch")
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("ambiguous fields: %v", errs)
	}
	for _, f := range []struct{ key, old, want, anchor string }{
		{"Checkpoint", prev, strconv.Itoa(number), "Execution"},
		{"Checkpoint record", oldPath, path, "## Checkpoint"},
	} {
		re := regexp.MustCompile(`(?m)^[ \t]*` + f.key + `:[ \t]*(.*)$`)
		matches := re.FindAllStringSubmatch(state, -1)
		line := f.key + ": " + f.want
		switch len(matches) {
		case 0:
			anchor := regexp.MustCompile(`(?m)^` + f.anchor + `(?:: [^\n]*)?$`)
			if len(anchor.FindAllString(state, -1)) != 1 {
				return nil, fmt.Errorf("ambiguous insertion point")
			}
			state = anchor.ReplaceAllString(state, "$0\n"+line)
		case 1:
			v := strings.TrimSpace(matches[0][1])
			if v != "" && v != f.old && v != f.want {
				return nil, fmt.Errorf("conflicting %s", f.key)
			}
			state = re.ReplaceAllString(state, line)
		default:
			return nil, fmt.Errorf("duplicate %s", f.key)
		}
	}
	header, current, ok := strings.Cut(state, "## CURRENT\n")
	if !ok || !strings.Contains(header, "\nCheckpoint: "+strconv.Itoa(number)+"\n") || !strings.Contains(current, "## Checkpoint\nCheckpoint record: "+path+"\n") {
		return nil, fmt.Errorf("misplaced checkpoint identity")
	}
	// Revalidate the corrected snapshot with the existing V3 validator.
	if err := os.WriteFile(filepath.Join(dir, "state.md"), []byte(state), 0600); err != nil {
		return nil, err
	}
	if err := ValidateCheckpointConsistency(dir); err != nil {
		return nil, err
	}
	if err := ValidateCheckpointRecordConsistency(dir, number); err != nil {
		return nil, err
	}
	return []byte(state), nil
}
