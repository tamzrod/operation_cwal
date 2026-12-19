package v3

// U10 (V3-ROAD-001): immutable input capture beside scope collection.
//
// CaptureImplementationInputs records the verified implementation inputs of a
// quiescent worktree as an immutable, content-addressed manifest: the baseline
// parent commit plus every authorized changed path with its operation, mode
// and exact Git blob. The implementation tree is written through a temporary
// private Git index outside tracked files, seeded from the parent, so the real
// index and worktree are never mutated and no publication record is written.
// Unrelated real-index/worktree changes and ambiguous paths fail closed; a
// changed path can never silently enter the snapshot because captured content
// is re-verified against the worktree before the capture is returned.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Input operations recorded for each authorized changed path.
const (
	InputOperationAdd    = "add"
	InputOperationModify = "modify"
	InputOperationDelete = "delete"
)

// CapturedInputEntry is one immutable manifest row: a repository-relative
// path with its operation, Git tree mode and exact blob identity. Deleted
// paths carry the parent mode and an empty blob.
type CapturedInputEntry struct {
	Path      string `json:"path"`
	Operation string `json:"operation"`
	Mode      string `json:"mode"`
	Blob      string `json:"blob,omitempty"`
}

// CapturedInputs is the immutable result of a successful capture. Entries are
// sorted by path; Parent and TreeSHA identify the baseline commit and the
// implementation tree written through the private index. The fingerprint binds
// parent, tree and every manifest row so any later change is detectable.
type CapturedInputs struct {
	Parent  string
	TreeSHA string
	Entries []CapturedInputEntry

	fingerprint string
}

// Fingerprint returns the deterministic SHA-256 binding of the captured
// inputs: parent commit, implementation tree and every manifest row.
func (c *CapturedInputs) Fingerprint() string {
	if c == nil {
		return ""
	}
	return c.fingerprint
}

// CaptureImplementationInputs captures the immutable implementation inputs at
// root for the authorized changed-path set. It fails closed on: an empty or
// unresolved root, an empty or ambiguous authorization set (duplicate, empty,
// absolute, traversal or quoted paths), an unborn HEAD, any worktree or index
// change outside the authorized set, rename/copy or conflicted entries,
// non-regular files, deletions absent from the parent, and any content drift
// between blob capture and the final re-verification. The real index, the
// worktree and every publication record are never written; only immutable
// content-addressed Git objects and a private temporary index are created.
func CaptureImplementationInputs(root string, authorizedPaths []string) (*CapturedInputs, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("input capture requires a resolved repository root")
	}
	authorized, err := normalizeAuthorizedPaths(authorizedPaths)
	if err != nil {
		return nil, err
	}

	parent, err := runGitCapture(root, nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("input capture requires a committed baseline parent: %w", err)
	}
	parent = strings.TrimSpace(parent)
	if parent == "" {
		return nil, fmt.Errorf("input capture requires a committed baseline parent")
	}

	status, err := runGitCapture(root, nil, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("failed to enumerate worktree and index changes: %w", err)
	}
	changes, err := parseCaptureStatus(string(status), authorized)
	if err != nil {
		return nil, err
	}

	entries := make([]CapturedInputEntry, 0, len(changes))
	for _, ch := range changes {
		entry, err := captureEntry(root, parent, ch)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })

	treeSHA, err := writePrivateTree(root, parent, entries)
	if err != nil {
		return nil, err
	}

	// A changed path cannot silently enter the snapshot: re-verify every
	// captured blob and the unrelated-change boundary against the live
	// worktree before returning the immutable capture.
	if err := reverifyCapture(root, parent, authorized, entries); err != nil {
		return nil, err
	}

	captured := &CapturedInputs{
		Parent:  parent,
		TreeSHA: treeSHA,
		Entries: entries,
	}
	captured.fingerprint = manifestContentSHA256([]byte(captureFingerprintBody(parent, treeSHA, entries)))
	return captured, nil
}

// CaptureParentInputs captures the unmodified parent tree as the frozen input
// identity for a clean worktree: no changed paths exist, so the implementation
// tree is the parent tree itself. It fails closed on an unborn HEAD and on any
// worktree change (a dirty tree must go through CaptureImplementationInputs
// with an explicit authorized set). The fingerprint binds parent, tree and the
// empty manifest through the same canonical body as CaptureImplementationInputs.
// The real index and worktree are never written.
func CaptureParentInputs(root string) (*CapturedInputs, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("input capture requires a resolved repository root")
	}

	parent, err := runGitCapture(root, nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("input capture requires a committed baseline parent: %w", err)
	}
	parent = strings.TrimSpace(parent)
	if parent == "" {
		return nil, fmt.Errorf("input capture requires a committed baseline parent")
	}

	status, err := runGitCapture(root, nil, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("failed to verify the clean-tree boundary: %w", err)
	}
	if strings.TrimSpace(string(status)) != "" {
		return nil, fmt.Errorf("clean-tree capture requires an unchanged worktree; changed paths must be captured with an explicit authorized set")
	}

	treeSHA, err := runGitCapture(root, nil, "rev-parse", parent+"^{tree}")
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the parent tree: %w", err)
	}
	treeSHA = strings.TrimSpace(treeSHA)

	captured := &CapturedInputs{
		Parent:  parent,
		TreeSHA: treeSHA,
	}
	captured.fingerprint = manifestContentSHA256([]byte(captureFingerprintBody(parent, treeSHA, nil)))
	return captured, nil
}

// normalizeAuthorizedPaths validates and deduplicates the authorized set.
// Duplicates, empty, absolute, traversal, trailing-slash and quoted paths are
// ambiguous and rejected instead of silently normalized.
func normalizeAuthorizedPaths(authorizedPaths []string) (map[string]bool, error) {
	if len(authorizedPaths) == 0 {
		return nil, fmt.Errorf("input capture requires an explicit authorized changed-path set")
	}
	authorized := make(map[string]bool, len(authorizedPaths))
	for _, p := range authorizedPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("ambiguous authorized path: empty path rejected")
		}
		if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
			return nil, fmt.Errorf("ambiguous authorized path %q: absolute or backslash paths rejected", p)
		}
		if strings.HasPrefix(p, `"`) {
			return nil, fmt.Errorf("ambiguous authorized path %q: quoted paths are not supported", p)
		}
		clean := filepath.ToSlash(p)
		for _, seg := range strings.Split(clean, "/") {
			if seg == ".." {
				return nil, fmt.Errorf("ambiguous authorized path %q: traversal rejected", p)
			}
		}
		clean = strings.TrimSuffix(clean, "/")
		if clean == "" || clean == "." {
			return nil, fmt.Errorf("ambiguous authorized path %q: repository root is not an authorized path", p)
		}
		if authorized[clean] {
			return nil, fmt.Errorf("ambiguous authorized path %q: duplicate entry rejected", p)
		}
		authorized[clean] = true
	}
	return authorized, nil
}

// captureChange is one parsed status row restricted to an authorized path.
type captureChange struct {
	path      string
	index     byte // X: index-vs-HEAD status
	worktree  byte // Y: worktree-vs-index status
	untracked bool
}

// parseCaptureStatus parses porcelain v1 output and enforces the boundary:
// every change must be authorized, and no entry may be ambiguous (rename,
// copy, conflict or divergent staged/worktree state).
func parseCaptureStatus(status string, authorized map[string]bool) ([]captureChange, error) {
	var changes []captureChange
	for _, line := range strings.Split(status, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 4 {
			return nil, fmt.Errorf("ambiguous worktree status entry %q", line)
		}
		x, y := line[0], line[1]
		entry := line[3:]
		if strings.Contains(entry, " -> ") {
			return nil, fmt.Errorf("ambiguous rename or copy entry %q: rename semantics are not authorized for capture", line)
		}
		if strings.HasPrefix(entry, `"`) {
			return nil, fmt.Errorf("ambiguous quoted status path %q", line)
		}
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("ambiguous worktree status entry %q", line)
		}
		if !authorized[entry] {
			return nil, fmt.Errorf("unrelated change %q outside the authorized set blocks capture; foreign bytes never become publication inputs", entry)
		}
		if x == '?' && y == '?' {
			changes = append(changes, captureChange{path: entry, untracked: true})
			continue
		}
		switch {
		case x == 'M' && y == ' ':
			changes = append(changes, captureChange{path: entry, index: x, worktree: y})
		case x == ' ' && y == 'M':
			changes = append(changes, captureChange{path: entry, index: x, worktree: y})
		case x == 'A' && y == ' ':
			changes = append(changes, captureChange{path: entry, index: x, worktree: y})
		case (x == 'D' && y == ' ') || (x == ' ' && y == 'D'):
			changes = append(changes, captureChange{path: entry, index: x, worktree: y})
		default:
			return nil, fmt.Errorf("ambiguous status %q%c for path %q: staged and worktree states must agree for capture", x, y, entry)
		}
	}
	if len(changes) == 0 {
		return nil, fmt.Errorf("no authorized changed paths captured; an empty implementation set cannot authorize publication")
	}
	return changes, nil
}

// captureEntry resolves one change to its immutable manifest row: exact blob
// for additions and modifications, parent mode for deletions.
func captureEntry(root, parent string, ch captureChange) (CapturedInputEntry, error) {
	full := filepath.Join(root, filepath.FromSlash(ch.path))
	switch {
	case ch.untracked || ch.index == 'A':
		info, err := os.Lstat(full)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to inspect added path %s: %w", ch.path, err)
		}
		if !info.Mode().IsRegular() {
			return CapturedInputEntry{}, fmt.Errorf("ambiguous path %s: only regular files are authorized for capture", ch.path)
		}
		content, err := os.ReadFile(full)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to read added path %s: %w", ch.path, err)
		}
		blob, err := writeBlob(root, content)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to capture blob for %s: %w", ch.path, err)
		}
		return CapturedInputEntry{Path: ch.path, Operation: InputOperationAdd, Mode: worktreeFileMode(info), Blob: blob}, nil

	case ch.index == 'M' || ch.worktree == 'M':
		info, err := os.Lstat(full)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to inspect modified path %s: %w", ch.path, err)
		}
		if !info.Mode().IsRegular() {
			return CapturedInputEntry{}, fmt.Errorf("ambiguous path %s: only regular files are authorized for capture", ch.path)
		}
		content, err := os.ReadFile(full)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to read modified path %s: %w", ch.path, err)
		}
		blob, err := writeBlob(root, content)
		if err != nil {
			return CapturedInputEntry{}, fmt.Errorf("failed to capture blob for %s: %w", ch.path, err)
		}
		return CapturedInputEntry{Path: ch.path, Operation: InputOperationModify, Mode: worktreeFileMode(info), Blob: blob}, nil

	default: // deletion
		if _, err := os.Lstat(full); err == nil {
			return CapturedInputEntry{}, fmt.Errorf("ambiguous path %s: deleted path still exists in the worktree", ch.path)
		} else if !os.IsNotExist(err) {
			return CapturedInputEntry{}, fmt.Errorf("failed to inspect deleted path %s: %w", ch.path, err)
		}
		mode, err := parentTreeMode(root, parent, ch.path)
		if err != nil {
			return CapturedInputEntry{}, err
		}
		return CapturedInputEntry{Path: ch.path, Operation: InputOperationDelete, Mode: mode}, nil
	}
}

// writePrivateTree writes the implementation tree through a temporary private
// Git index outside tracked files, seeded from the parent. The real index is
// never read for writing or modified; only immutable objects are created.
func writePrivateTree(root, parent string, entries []CapturedInputEntry) (string, error) {
	tmpDir, err := os.MkdirTemp("", "cwal-input-capture-")
	if err != nil {
		return "", fmt.Errorf("failed to create private capture index directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	indexFile := filepath.Join(tmpDir, "index")
	env := []string{"GIT_INDEX_FILE=" + indexFile}

	if _, err := runGitCapture(root, env, "read-tree", parent); err != nil {
		return "", fmt.Errorf("failed to seed private capture index from parent: %w", err)
	}
	for _, e := range entries {
		var args []string
		switch e.Operation {
		case InputOperationAdd, InputOperationModify:
			args = []string{"update-index", "--add", "--cacheinfo", fmt.Sprintf("%s,%s,%s", e.Mode, e.Blob, e.Path)}
		case InputOperationDelete:
			args = []string{"update-index", "--force-remove", e.Path}
		default:
			return "", fmt.Errorf("unknown capture operation %q for path %s", e.Operation, e.Path)
		}
		if _, err := runGitCapture(root, env, args...); err != nil {
			return "", fmt.Errorf("failed to apply %s of %s to private capture index: %w", e.Operation, e.Path, err)
		}
	}
	treeSHA, err := runGitCapture(root, env, "write-tree")
	if err != nil {
		return "", fmt.Errorf("failed to write private implementation tree: %w", err)
	}
	return strings.TrimSpace(treeSHA), nil
}

// reverifyCapture re-checks the live worktree after the tree is written:
// every captured blob must still match its path and no new unrelated change
// may have appeared. Any drift fails closed so a changed path can never
// silently enter the snapshot.
func reverifyCapture(root, parent string, authorized map[string]bool, entries []CapturedInputEntry) error {
	for _, e := range entries {
		switch e.Operation {
		case InputOperationAdd, InputOperationModify:
			content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
			if err != nil {
				return fmt.Errorf("post-capture drift on %s: %w", e.Path, err)
			}
			current, err := hashBlobContent(root, content)
			if err != nil {
				return fmt.Errorf("failed to re-verify blob for %s: %w", e.Path, err)
			}
			if current != e.Blob {
				return fmt.Errorf("post-capture drift on %s: content changed after capture; snapshot rejected", e.Path)
			}
		case InputOperationDelete:
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(e.Path))); err == nil {
				return fmt.Errorf("post-capture drift on %s: deleted path reappeared; snapshot rejected", e.Path)
			}
		}
	}
	status, err := runGitCapture(root, nil, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return fmt.Errorf("failed to re-check worktree boundary: %w", err)
	}
	if _, err := parseCaptureStatus(string(status), authorized); err != nil {
		return fmt.Errorf("post-capture boundary violation: %w", err)
	}
	return nil
}

// hashBlobContent returns the Git blob identity of content without writing it.
func hashBlobContent(root string, content []byte) (string, error) {
	cmd := exec.Command("git", "hash-object", "--stdin")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(string(content))
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to hash blob content: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// writeBlob stores content as an immutable Git blob and returns its identity.
func writeBlob(root string, content []byte) (string, error) {
	cmd := exec.Command("git", "hash-object", "-w", "--stdin")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(string(content))
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to write blob: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// parentTreeMode returns the Git tree mode of path in the parent commit.
func parentTreeMode(root, parent, path string) (string, error) {
	out, err := runGitCapture(root, nil, "ls-tree", parent, "--", path)
	if err != nil {
		return "", fmt.Errorf("failed to read parent tree for deleted path %s: %w", path, err)
	}
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
	if line == "" {
		return "", fmt.Errorf("deleted path %s is absent from the parent commit; deletion semantics are ambiguous", path)
	}
	fields := strings.Fields(line)
	if len(fields) < 3 || fields[1] != "blob" {
		return "", fmt.Errorf("ambiguous parent entry for deleted path %s: only blobs are supported", path)
	}
	return fields[0], nil
}

// worktreeFileMode maps a regular worktree file to its Git tree mode.
func worktreeFileMode(info os.FileInfo) string {
	if info.Mode().Perm()&0111 != 0 {
		return "100755"
	}
	return "100644"
}

// captureFingerprintBody builds the canonical fingerprint preimage binding
// parent, tree and every manifest row.
func captureFingerprintBody(parent, treeSHA string, entries []CapturedInputEntry) string {
	var b strings.Builder
	b.WriteString("parent=" + parent + "\n")
	b.WriteString("tree=" + treeSHA + "\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "%s|%s|%s|%s\n", e.Path, e.Operation, e.Mode, e.Blob)
	}
	return b.String()
}

// runGitCapture runs a Git command at root with optional extra environment
// assignments and returns trimmed stdout. --no-optional-locks guarantees the
// real index is never refreshed or written by read-only commands such as
// status, so the unrelated real index stays untouched.
func runGitCapture(root string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = root
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}