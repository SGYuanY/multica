package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestIssueSessionPolicyClaims(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	for _, tc := range []struct {
		name                 string
		runs                 int
		wantSession, wantDir string
	}{
		{"disabled", 5, "s", "/existing"},
		{"third resume", 3, "s", "/existing"},
		{"fourth resume", 4, "", "/existing"},
		{"new thread resets limit", 4, "fresh", "/existing"},
		{"handoff", 1, "", "/existing"},
		{"step changed", 1, "", "/existing"},
		{"pressure", 1, "", "/existing"},
		{"older runtime", 4, "", ""},
		{"different runtime", 4, "", ""},
		{"manual rerun", 4, "s", "/existing"},
		{"explicit fresh", 4, "", ""},
		{"retry", 4, "s", "/existing"},
		{"old failure", 2, "", "/existing"},
		{"successful recovery", 1, "s", "/existing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MULTICA_ISSUE_SESSION_POLICY", fmt.Sprint(tc.name != "disabled"))
			agentID, runtimeID, daemonID := createRuntimeGuardAgent(t, t.Context())
			issue := dbfx.Issue(t, "session policy", testutil.Cols{"status": "in_progress"})
			var last string
			for i := 0; i < tc.runs; i++ {
				ts := testutil.Raw(fmt.Sprintf("now() - interval '%d minutes'", 10-i))
				values := testutil.Cols{"runtime_id": runtimeID, "issue_id": issue, "session_id": "s", "work_dir": "/existing",
					"status": "completed", "workflow_step": "in_progress", "started_at": ts, "completed_at": ts}
				if i == tc.runs-1 {
					switch tc.name {
					case "step changed":
						values["workflow_step"] = "in_review"
					case "different runtime":
						values["runtime_id"] = createRuntimeGuardRuntime(t, t.Context(), "codex")
					case "pressure":
						values["result"] = `{"rotate_session":true}`
					case "new thread resets limit":
						values["session_id"] = "fresh"
					case "old failure":
						values["status"] = "failed"
						values["failure_reason"] = "agent_error.unknown"
						values["error"] = `{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].output[2].image_url"}}`
					case "successful recovery":
						values["retired_session_id"] = "old"
					}
				}
				last = dbfx.Task(t, agentID, values)
			}
			claim := testutil.Cols{"runtime_id": runtimeID, "issue_id": issue, "workflow_step": "in_progress"}
			caps := protocol.DaemonCapabilityCheckoutKeepsWorkV1
			switch tc.name {
			case "manual rerun", "explicit fresh":
				claim["rerun_of_task_id"] = last
				claim["force_fresh_session"] = true
				if tc.name == "explicit fresh" {
					claim["context"] = `{"fresh_rerun":true}`
				}
			case "older runtime":
				caps = ""
			case "handoff", "retry":
				claim["context"] = `{"workflow_handoff_revision":9}`
				if tc.name == "retry" {
					claim["retry_of_task_id"] = last
				}
			}
			dbfx.Task(t, agentID, claim)
			got := claimTaskForRuntimeGuardWithCapabilities(t, runtimeID, daemonID, caps)
			if got.PriorSessionID != tc.wantSession || got.PriorWorkDir != tc.wantDir {
				t.Fatalf("claim = %q, %q, want %q, %q", got.PriorSessionID, got.PriorWorkDir, tc.wantSession, tc.wantDir)
			}
			if want := tc.wantSession == "" && tc.name != "explicit fresh"; got.PriorSessionResumeUnavailable != want {
				t.Fatalf("continuity notice = %v, want %v", got.PriorSessionResumeUnavailable, want)
			}
		})
	}
}

func TestIssueSessionPolicyCompletionSurvivesNextClaim(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}
	t.Setenv("MULTICA_ISSUE_SESSION_POLICY", "1")
	agentID, runtimeID, daemonID := createRuntimeGuardAgent(t, t.Context())
	issue := dbfx.Issue(t, "completed session", testutil.Cols{"status": "in_progress"})
	task := dbfx.Task(t, agentID, testutil.Cols{"runtime_id": runtimeID, "issue_id": issue, "status": "running", "started_at": testutil.Raw("now()")})
	w := httptest.NewRecorder()
	req := daemonTaskRequest(t, "/api/daemon/tasks/"+task+"/complete", task, map[string]any{
		"output": "done", "work_dir": "/existing", "session_id": "full", "rotate_session": true,
	})
	testHandler.CompleteTask(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("completion status=%d body=%s", w.Code, w.Body.String())
	}
	dbfx.Task(t, agentID, testutil.Cols{"runtime_id": runtimeID, "issue_id": issue})
	got := claimTaskForRuntimeGuardWithCapabilities(t, runtimeID, daemonID, protocol.DaemonCapabilityCheckoutKeepsWorkV1)
	if got.PriorSessionID != "" || got.PriorWorkDir != "/existing" || !got.PriorSessionResumeUnavailable || !got.IssueSessionRotated {
		t.Fatalf("resumed unexpectedly: %+v", got)
	}
}
