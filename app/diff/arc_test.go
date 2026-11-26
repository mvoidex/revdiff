package diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The proprietary Arc client needs a mounted repository. This substitute records
// exact argv (including path boundaries) and supplies the client's JSON/patch formats.
func setupArcClient(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ARC_TEST_ROOT", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
case "$1" in
info) test "$2" = --json && test -z "$ARC_TEST_NO_MOUNT" ;;
root) printf '%s\n' "$ARC_TEST_ROOT" ;;
diff|show|status|merge-base)
    printf '%s\0' "$@" > "$ARC_TEST_ROOT/args-$1"
    cat "$ARC_TEST_ROOT/out-$1" ;;
*) exit 2 ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "arc"), []byte(script), 0o700)) //nolint:gosec // executable test fixture
	return dir
}

func TestArcDetection(t *testing.T) {
	dir := setupArcClient(t)
	sub := filepath.Join(dir, "nested")
	require.NoError(t, os.MkdirAll(filepath.Join(sub, ".git"), 0o750))
	vcs, root := DetectVCS(sub)
	assert.Equal(t, VCSArc, vcs)
	assert.Equal(t, dir, root)
	t.Setenv("ARC_TEST_NO_MOUNT", "1")
	vcs, root = DetectVCS(sub)
	assert.Equal(t, VCSGit, vcs)
	assert.Equal(t, sub, root)
}

func TestArcReview(t *testing.T) {
	dir := setupArcClient(t)
	a := NewArc(dir)
	output := func(command, data string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "out-"+command), []byte(data), 0o600))
	}
	args := func(command string) []string {
		b, err := os.ReadFile(filepath.Join(dir, "args-"+command)) //nolint:gosec // test-owned command log
		require.NoError(t, err)
		return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	}
	const path = "nested/a b.go"
	output("diff", `[{"names":[{"path":"nested/a b.go","status":"modified"},{"path":"add","status":"new file"},{"path":"gone","status":"deleted"}]}]`)
	for _, tc := range []struct {
		ref    string
		staged bool
		flags  []string
	}{
		{"", false, nil}, {"", true, []string{"--cached"}},
		{"HEAD", false, []string{"HEAD"}}, {"trunk", true, []string{"--cached", "trunk"}},
		{"trunk..HEAD", false, []string{"trunk", "HEAD"}}, {"trunk...", false, []string{"--base", "trunk", "HEAD"}},
	} {
		files, err := a.ChangedFiles(tc.ref, tc.staged)
		require.NoError(t, err)
		assert.Equal(t, []FileEntry{{Path: path, Status: FileModified}, {Path: "add", Status: FileAdded}, {Path: "gone", Status: FileDeleted}}, files)
		expected := append([]string{"diff", "--no-color", "--name-status", "--json"}, tc.flags...)
		assert.Equal(t, append(expected, "--"), args("diff"))
	}

	output("diff", "--- a/old\n+++ b/new\n@@ -1 +1 @@\n-before\n+after\n")
	output("show", "before\nline 2\nline 3\nline 4\n")
	output("merge-base", "common\n")
	for _, tc := range []struct {
		ref    string
		staged bool
		old    string
		flags  []string
	}{
		{"", false, "", nil}, {"", true, "HEAD", []string{"--cached"}},
		{"trunk", true, "trunk", []string{"--cached", "trunk"}},
		{"trunk..HEAD", false, "trunk", []string{"trunk", "HEAD"}},
		{"trunk...HEAD", false, "common", []string{"--base", "trunk", "HEAD"}},
	} {
		lines, err := a.FileDiff(FileDiffRequest{Path: path, Ref: tc.ref, Staged: tc.staged, ContextLines: 1})
		require.NoError(t, err)
		require.Len(t, lines, 3)
		assert.Equal(t, 1, lines[1].NewNum)
		assert.Equal(t, "after", lines[1].Content)
		assert.Equal(t, ChangeDivider, lines[2].ChangeType)
		assert.Equal(t, []string{"show", tc.old + ":" + path}, args("show"))
		expected := append([]string{"diff", "--no-color", "--git", "-U1"}, tc.flags...)
		assert.Equal(t, append(expected, "--", path), args("diff"))
	}
	assert.Equal(t, []string{"merge-base", "trunk", "HEAD"}, args("merge-base"))
	output("status", `{"status":{"untracked":[{"path":"new file"}]}}`)
	paths, err := a.UntrackedFiles()
	require.NoError(t, err)
	assert.Equal(t, []string{"new file"}, paths)

	output("diff", "invalid json")
	_, err = a.ChangedFiles("", true)
	require.ErrorContains(t, err, "decode arc diff")
}
