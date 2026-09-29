package projects

import (
	"testing"
)

// A harness session that touches several directories leaves the same session ID
// on more than one project. Lookup must not depend on map iteration order, or
// MergeActivities rewrites an arbitrary project's path on each run and the
// registry never reaches a fixed point.
func TestFindProjectByActivitySessionIsDeterministic(t *testing.T) {
	const session = "c70728b3-3ab2-4f6b-882d-da35d09d509a"
	registry := map[string]Project{
		"alpha":   {Name: "alpha", Path: "/tmp/root/alpha", ActivitySessionID: session},
		"beta":    {Name: "beta", Path: "/tmp/root/beta", ActivitySessionID: session},
		"gamma":   {Name: "gamma", Path: "/tmp/root/gamma", ActivitySessionID: session},
		"delta":   {Name: "delta", Path: "/tmp/root/delta", ActivitySessionID: session},
		"epsilon": {Name: "epsilon", Path: "/tmp/root/epsilon", ActivitySessionID: session},
	}

	// Without a path hint the choice must still be the same every time.
	first, _, ok := findProjectByActivitySession(registry, session, "")
	if !ok {
		t.Fatal("session lookup found nothing")
	}
	for i := 0; i < 200; i++ {
		name, _, ok := findProjectByActivitySession(registry, session, "")
		if !ok || name != first {
			t.Fatalf("lookup returned %q, want a stable %q", name, first)
		}
	}
}

// When the record's path matches a project carrying the session, that project
// wins, so directories touched by one session stay attached to their own entry.
func TestFindProjectByActivitySessionPrefersMatchingPath(t *testing.T) {
	const session = "shared-session"
	registry := map[string]Project{
		"parent": {Name: "parent", Path: "/tmp/root", ActivitySessionID: session},
		"child":  {Name: "child", Path: "/tmp/root/child", ActivitySessionID: session},
	}

	for i := 0; i < 100; i++ {
		name, project, ok := findProjectByActivitySession(registry, session, "/tmp/root/child")
		if !ok || name != "child" || project.Path != "/tmp/root/child" {
			t.Fatalf("lookup = %q (%s), want child", name, project.Path)
		}
	}
}
