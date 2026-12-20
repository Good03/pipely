package pipely

import (
	"reflect"
	"testing"
)

func TestBranchHelpers(t *testing.T) {
	for in, want := range map[string]string{"refs/heads/main": "main", "main": "main", "": "", "refs/tags/v1": "refs/tags/v1"} {
		if got := ShortBranch(in); got != want {
			t.Errorf("ShortBranch(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"main": "refs/heads/main", "refs/heads/main": "refs/heads/main", "refs/pull/1/merge": "refs/pull/1/merge", "": ""} {
		if got := BranchRef(in); got != want {
			t.Errorf("BranchRef(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPATFromEnvOrder(t *testing.T) {
	t.Setenv("AZURE_DEVOPS_EXT_PAT", "")
	t.Setenv("PIPELY_PAT", "second")
	if got := PATFromEnv(); got != "second" {
		t.Fatalf("PATFromEnv() = %q, want second", got)
	}
	t.Setenv("AZURE_DEVOPS_EXT_PAT", "first")
	if got := PATFromEnv(); got != "first" {
		t.Fatalf("PATFromEnv() = %q, want first", got)
	}
}

func TestPATSourceBasicAuth(t *testing.T) {
	got, err := PATSource("secret").Authorization(t.Context())
	if err != nil || got != "Basic OnNlY3JldA==" {
		t.Fatalf("Authorization() = %q, %v", got, err)
	}
}

func groupFixture() Config {
	return Config{Org: "o", Project: "p", Groups: []Group{
		{Name: "a", Org: "o", Project: "p", Members: []RunOptions{{PipelineID: 1}}},
		{Name: "a", Org: "o", Project: "other", Members: []RunOptions{{PipelineID: 2}}},
		{Name: "b", Org: "o", Project: "p", Members: []RunOptions{{PipelineID: 3}}},
	}}
}

func TestGroupsInContext(t *testing.T) {
	got := groupFixture().GroupsInContext()
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Fatalf("GroupsInContext() = %+v", got)
	}
}

func TestDeleteGroupLeavesCopiesUntouched(t *testing.T) {
	original := groupFixture()
	next := original
	if err := next.DeleteGroup("a"); err != nil {
		t.Fatal(err)
	}
	if len(next.Groups) != 2 || next.Groups[0].Project != "other" || next.Groups[1].Name != "b" {
		t.Fatalf("after delete: %+v", next.Groups)
	}
	if !reflect.DeepEqual(original, groupFixture()) {
		t.Fatalf("DeleteGroup modified the original configuration: %+v", original.Groups)
	}
	if err := next.DeleteGroup("missing"); err == nil {
		t.Fatal("DeleteGroup(missing) returned no error")
	}
}

func TestPutGroupLeavesCopiesUntouched(t *testing.T) {
	original := groupFixture()
	next := original
	if err := PutGroup(&next, Group{Name: "a", Org: "o", Project: "p", Members: []RunOptions{{PipelineID: 9}}}); err != nil {
		t.Fatal(err)
	}
	if next.Groups[0].Members[0].PipelineID != 9 {
		t.Fatalf("PutGroup did not replace: %+v", next.Groups)
	}
	if !reflect.DeepEqual(original, groupFixture()) {
		t.Fatalf("PutGroup modified the original configuration: %+v", original.Groups)
	}
}

func TestUpsertMember(t *testing.T) {
	g := Group{Members: []RunOptions{{PipelineID: 1}, {PipelineID: 2}}}
	before := g.Members
	g.UpsertMember(RunOptions{PipelineID: 2, Branch: "dev"})
	g.UpsertMember(RunOptions{PipelineID: 3})
	want := []RunOptions{{PipelineID: 1}, {PipelineID: 2, Branch: "dev"}, {PipelineID: 3}}
	if !reflect.DeepEqual(g.Members, want) {
		t.Fatalf("members = %+v, want %+v", g.Members, want)
	}
	if before[1].Branch != "" {
		t.Fatal("UpsertMember modified the previous member slice")
	}
}
