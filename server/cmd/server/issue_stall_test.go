package main

import (
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestIssueStallAlerts(t *testing.T) {
	if testPool == nil {
		t.Skip("database not available")
	}
	fx := testutil.New(testPool, testWorkspaceID, testUserID)
	runtimeID := fx.Runtime(t, "stall test")
	agentID := fx.Agent(t, "stall test", runtimeID, testutil.Cols{"status": "idle"})
	issueID := fx.Issue(t, "stall test", testutil.Cols{"status": "in_progress", "assignee_type": "agent", "assignee_id": agentID})
	failed := fx.Task(t, agentID, testutil.Cols{"runtime_id": runtimeID, "issue_id": issueID, "status": "failed", "completed_at": testutil.Raw("now() - interval '3 minutes'")})
	q := db.New(testPool)
	check := func(want bool) {
		t.Helper()
		rows, err := q.ListStalledIssueFailures(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		cb := func(r db.ListStalledIssueFailuresRow) {
			if util.UUIDToString(r.TaskID) == failed {
				count++
			}
		}
		seen := reportStalledIssues(rows, nil, cb)
		reportStalledIssues(rows, seen, cb)
		if (want && count != 1) || (!want && count != 0) {
			t.Fatalf("alerts = %d, expected one alert = %v", count, want)
		}
	}
	check(false)
	fx.Exec(t, "UPDATE agent_task_queue SET completed_at = now() - interval '6 minutes' WHERE id=$1", failed)
	check(true)
	fx.Exec(t, "UPDATE agent SET status='working' WHERE id=$1", agentID)
	check(false)
	fx.Exec(t, "UPDATE agent SET status='idle' WHERE id=$1", agentID)
	fx.Exec(t, "UPDATE issue SET status='in_review' WHERE id=$1", issueID)
	check(false)
	fx.Exec(t, "UPDATE issue SET status='in_progress' WHERE id=$1", issueID)
	check(true)
	next := fx.Task(t, agentID, testutil.Cols{"runtime_id": runtimeID, "issue_id": issueID, "status": "queued"})
	check(false)
	fx.Exec(t, "UPDATE agent_task_queue SET status='completed',completed_at=now() WHERE id=$1", next)
	check(false)
}
