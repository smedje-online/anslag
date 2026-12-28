package gitrepo

import (
	"reflect"
	"strings"
	"testing"
)

func TestParsePorcelain(t *testing.T) {
	oid := strings.Repeat("a", 40)
	output := "1 MM N... 100644 100644 100644 " + oid + " " + oid + " both\x00" +
		"2 C. N... 100644 100644 100644 " + oid + " " + oid + " C100  copied \t\x00from\n\x00" +
		"u UD N... 100644 100644 000000 100644 " + oid + " " + oid + " " + oid + " conflict\x00" +
		"? \xff\x00"
	got, err := parseChanges(output)
	want := []Change{
		{Path: "both", Code: "MM", Index: "modified", Worktree: "modified"},
		{Path: " copied \t", OriginalPath: "from\n", Code: "C.", Index: "copied", Worktree: "unchanged"},
		{Path: "conflict", Code: "UD", Index: "unmerged", Worktree: "unmerged"},
		{Path: "\xff", PathBase64: "/w==", Code: "??", Index: "unchanged", Worktree: "untracked"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v (%v), want %+v", got, err, want)
	}
}

func TestCountsKeepChangeTypesSeparateFromStaging(t *testing.T) {
	var counts Counts
	for _, change := range []Change{
		{Code: "AM", Index: "added", Worktree: "modified"},
		{Code: "MM", Index: "modified", Worktree: "modified"},
		{Code: "TD", Index: "type_changed", Worktree: "deleted"},
		{Code: "C.", Index: "copied", Worktree: "unchanged"},
		{Code: "R.", Index: "renamed", Worktree: "unchanged"},
		{Code: "??", Index: "unchanged", Worktree: "untracked"},
		{Code: "UD", Index: "unmerged", Worktree: "unmerged"},
	} {
		counts.add(change)
	}
	want := Counts{
		Staged: 5, Unstaged: 3, Added: 1, Modified: 2, Deleted: 1,
		Untracked: 1, Renamed: 1, Copied: 1, TypeChanged: 1, Conflicts: 1,
	}
	if counts != want {
		t.Fatalf("got %+v, want %+v", counts, want)
	}
}

func TestRejectMalformedPorcelain(t *testing.T) {
	cases := map[string]string{
		"missing terminator": "? filename",
		"unknown record":     "! unexpected\x00",
		"missing fields":     "1 MM N... 100644\x00",
		"invalid code":       "1 Z. N... 100644 100644 100644 oid oid path\x00",
		"missing source":     "2 R. N... 100644 100644 100644 oid oid R100 path\x00",
	}
	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := parseChanges(output); err == nil {
				t.Fatalf("malformed output accepted: %+v", got)
			}
		})
	}
}
