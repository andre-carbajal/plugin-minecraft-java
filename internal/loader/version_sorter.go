package loader

import (
	"sort"
	"strconv"
	"strings"
)

type VersionSorter []string

func (s VersionSorter) Len() int {
	return len(s)
}

func (s VersionSorter) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

func (s VersionSorter) Less(i, j int) bool {
	parts1 := strings.Split(s[i], ".")
	parts2 := strings.Split(s[j], ".")

	maxLen := max(len(parts1), len(parts2))
	for k := range maxLen {
		p1 := partAt(parts1, k)
		p2 := partAt(parts2, k)

		n1, err1 := strconv.Atoi(p1)
		n2, err2 := strconv.Atoi(p2)
		if err1 == nil && err2 == nil {
			if n1 != n2 {
				return n1 < n2
			}
			continue
		}
		if p1 != p2 {
			return p1 < p2
		}
	}

	return len(parts1) < len(parts2)
}

func partAt(parts []string, index int) string {
	if index < len(parts) {
		return parts[index]
	}
	return ""
}

func SortVersions(versions []string) {
	sort.Sort(sort.Reverse(VersionSorter(versions)))
}
