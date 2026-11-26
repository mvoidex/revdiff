package main

import (
	"fmt"
	"slices"

	"github.com/umputun/revdiff/app/diff"
)

// stagedPathFilter keeps an index-vs-base review scoped to paths currently staged
// against HEAD. Recompute the scope on reload because the index can change.
type stagedPathFilter struct{ diff.Renderer }

func (f stagedPathFilter) ChangedFiles(ref string, staged bool) ([]diff.FileEntry, error) {
	index, err := f.Renderer.ChangedFiles("", true)
	if err != nil {
		return nil, fmt.Errorf("list staged paths: %w", err)
	}
	if len(index) == 0 || ref == "" {
		return index, nil
	}
	paths := make(map[string]bool, len(index))
	for _, file := range index {
		paths[file.Path] = true
		if file.OldPath != "" {
			paths[file.OldPath] = true
		}
	}
	files, err := f.Renderer.ChangedFiles(ref, staged)
	if err != nil {
		return nil, fmt.Errorf("list changes against %s: %w", ref, err)
	}
	return slices.DeleteFunc(files, func(file diff.FileEntry) bool {
		return !paths[file.Path] && !paths[file.OldPath]
	}), nil
}
