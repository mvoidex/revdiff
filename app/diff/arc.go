package diff

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Arc reads diffs from a mounted Yandex Arc working copy.
type Arc struct {
	root string
}

// NewArc creates a renderer at the mount root returned by arc root.
func NewArc(root string) *Arc { return &Arc{root: root} }

// arcRoot checks the client rather than relying on an implementation-specific mount marker.
func arcRoot(dir string) string {
	if _, err := runVCS(dir, "arc", "info", "--json"); err != nil {
		return ""
	}
	out, err := runVCS(dir, "arc", "root")
	root := strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r")
	if err != nil || !filepath.IsAbs(root) {
		return ""
	}
	return root
}

// splitArcRef resolves omitted range endpoints to HEAD, as in Git. A single
// ref has no right endpoint because the index or worktree supplies that side.
func splitArcRef(ref string) (left, right string, mergeBase bool) {
	left, right, mergeBase = strings.Cut(ref, "...")
	if !mergeBase {
		var pair bool
		left, right, pair = strings.Cut(ref, "..")
		if !pair {
			return ref, "", false
		}
	}
	if left == "" {
		left = "HEAD"
	}
	if right == "" {
		right = "HEAD"
	}
	return left, right, mergeBase
}

func (a *Arc) diffArgs(ref string, staged bool, flags ...string) []string {
	args := append([]string{"diff", "--no-color"}, flags...)
	if staged {
		args = append(args, "--cached")
	}
	left, right, mergeBase := splitArcRef(ref)
	if mergeBase {
		args = append(args, "--base")
	}
	if left != "" {
		args = append(args, left)
	}
	if right != "" {
		args = append(args, right)
	}
	return append(args, "--")
}

type arcName struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

// ChangedFiles returns mount-relative paths. The listing and per-file diffs use the same endpoints.
func (a *Arc) ChangedFiles(ref string, staged bool) ([]FileEntry, error) {
	out, err := runVCS(a.root, "arc", a.diffArgs(ref, staged, "--name-status", "--json")...)
	if err != nil {
		return nil, err
	}
	var groups []struct {
		Names []arcName `json:"names"`
	}
	if err := json.Unmarshal([]byte(out), &groups); err != nil {
		return nil, fmt.Errorf("decode arc diff: %w", err)
	}
	var files []FileEntry
	for _, group := range groups {
		for _, name := range group.Names {
			status := FileModified
			switch name.Status {
			case "new file", "added":
				status = FileAdded
			case "deleted", "removed":
				status = FileDeleted
			}
			files = append(files, FileEntry{Path: name.Path, Status: status})
		}
	}
	return files, nil
}

// FileDiff reads the selected path afresh, including after returning from the source editor.
func (a *Arc) FileDiff(req FileDiffRequest) ([]DiffLine, error) {
	args := a.diffArgs(req.Ref, req.Staged, "--git", unifiedContextArg(req.ContextLines))
	out, err := runVCS(a.root, "arc", append(args, req.Path)...)
	if err != nil {
		return nil, err
	}
	total := 0
	if req.ContextLines > 0 && req.ContextLines < fullContextSentinel {
		total = a.oldLineCount(req)
	}
	return parseUnifiedDiff(out, total)
}

// oldLineCount supplies compact mode's trailing divider. ":path" reads the index.
func (a *Arc) oldLineCount(req FileDiffRequest) int {
	ref, right, mergeBase := splitArcRef(req.Ref)
	if ref == "" && req.Staged {
		ref = "HEAD"
	}
	if mergeBase {
		out, err := runVCS(a.root, "arc", "merge-base", ref, right)
		if err != nil {
			return 0
		}
		ref = strings.TrimSpace(out)
	}
	out, err := runVCS(a.root, "arc", "show", ref+":"+req.Path)
	if err != nil {
		return 0 // an added file has no old side
	}
	return countLines(out)
}

// UntrackedFiles returns files Arc reports outside its index.
func (a *Arc) UntrackedFiles() ([]string, error) {
	out, err := runVCS(a.root, "arc", "status", "--json", "-u", "all", "--no-ahead-behind")
	if err != nil {
		return nil, err
	}
	var status struct {
		Status struct {
			Untracked []arcName `json:"untracked"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		return nil, fmt.Errorf("decode arc status: %w", err)
	}
	files := make([]string, 0, len(status.Status.Untracked))
	for _, name := range status.Status.Untracked {
		files = append(files, name.Path)
	}
	return files, nil
}
