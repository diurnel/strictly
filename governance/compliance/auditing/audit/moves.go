package audit

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// moves maps the old path of each file Git recognizes as renamed since a commit to its path
// today. Both paths lie in the copy of that commit.
type moves map[string]string

// movedSince asks Git which files were renamed since a commit and roots their paths under the
// copy of that commit. Git names them from the top of the repository even when it runs in a
// subdirectory, so a file moved into that directory from outside it is found too.
func (c changes) movedSince(base, root string) (moves, error) {
	fields, err := c.tree.names("diff", "--find-renames", "--name-status", "--diff-filter=R", "--no-relative", "-z", base, "--")
	if err != nil {
		return nil, err
	}
	moved := moves{}
	for ; len(fields) >= 3; fields = fields[3:] {
		moved[filepath.Join(root, filepath.FromSlash(fields[1]))] = filepath.Join(root, filepath.FromSlash(fields[2]))
	}
	return moved, nil
}

// currentPath gives the path a file of the earlier commit has today.
func (m moves) currentPath(path string) string {
	if current, moved := m[path]; moved {
		return current
	}
	return path
}

// into lists, in order, the old paths of the files that moved into the target from outside it.
func (m moves) into(target string) []string {
	stayed := func(old string) bool { return !encloses(target, m[old]) || encloses(target, old) }
	return slices.Sorted(slices.Values(slices.DeleteFunc(slices.Collect(maps.Keys(m)), stayed)))
}

// encloses reports whether a path is the target itself or lies under it. A target that is one
// file encloses only that file.
func encloses(target, path string) bool {
	return path == target || strings.HasPrefix(path, target+string(filepath.Separator))
}
