package pipely

import "strings"

const branchRefPrefix = "refs/heads/"

// ShortBranch returns a branch name without its refs/heads/ prefix.
func ShortBranch(ref string) string {
	return strings.TrimPrefix(ref, branchRefPrefix)
}

// BranchRef returns a full Git ref for a branch name. Empty names and
// values that are already refs are returned unchanged.
func BranchRef(name string) string {
	if name == "" || strings.HasPrefix(name, "refs/") {
		return name
	}
	return branchRefPrefix + name
}
