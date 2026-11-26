package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/umputun/revdiff/app/diff"
	"github.com/umputun/revdiff/app/ui/mocks"
)

func TestStagedPathFilterReload(t *testing.T) {
	index := []diff.FileEntry{{Path: "dir/new", OldPath: "dir/old", Status: diff.FileRenamed}}
	filter := stagedPathFilter{&mocks.RendererMock{
		ChangedFilesFunc: func(ref string, staged bool) ([]diff.FileEntry, error) {
			require.True(t, staged)
			if ref == "" {
				return index, nil
			}
			require.Equal(t, "base", ref)
			return []diff.FileEntry{{Path: "dir/new"}, {Path: "dir/old"}, {Path: "other/new"}}, nil
		},
	}}
	files, err := filter.ChangedFiles("base", true)
	require.NoError(t, err)
	assert.Equal(t, []string{"dir/new", "dir/old"}, diff.FileEntryPaths(files))
	index = []diff.FileEntry{{Path: "other/new", Status: diff.FileModified}}
	files, err = filter.ChangedFiles("base", true)
	require.NoError(t, err)
	assert.Equal(t, []string{"other/new"}, diff.FileEntryPaths(files))
	index = nil
	files, err = filter.ChangedFiles("base", true)
	require.NoError(t, err)
	assert.Empty(t, files)
}
