package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/multica-ai/multica/server/internal/service"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func issueSessionBoundary(task db.AgentTaskQueue, prev db.GetIssueSessionHeadRow) string {
	var trigger struct {
		Revision *int64 `json:"workflow_handoff_revision"`
	}
	switch {
	case prev.Status == "failed" && service.ResumeUnsafeFailure(prev.FailureReason.String, prev.Error.String):
		return "unsafe_history"
	case prev.RetiredSessionID.Valid && (!prev.SessionID.Valid || prev.RetiredSessionID.String == prev.SessionID.String):
		return "retired"
	case prev.SessionRolloutMissing:
		return "missing_rollout"
	case json.Unmarshal(task.Context, &trigger) == nil && trigger.Revision != nil:
		return "workflow_handoff"
	case task.WorkflowStep.Valid && prev.WorkflowStep.Valid && task.WorkflowStep.String != prev.WorkflowStep.String:
		return "workflow_step"
	case prev.Suggested:
		return "runtime_hint"
	case prev.SessionID.Valid && prev.Uses >= 4:
		return "resume_limit"
	}
	return ""
}

// rotateIssueSession handles normal follow-ups. Explicit reruns name
// their own source and infrastructure retries carry the parent's context.
func (h *Handler) rotateIssueSession(r *http.Request, task db.AgentTaskQueue, resp *AgentTaskResponse) bool {
	if !service.IssueSessionPolicyEnabled() || task.RerunOfTaskID.Valid || task.RetryOfTaskID.Valid ||
		!task.IssueID.Valid || task.AutopilotRunID.Valid || service.IsTriageTask(task) {
		return false
	}
	prev, err := h.Queries.GetIssueSessionHead(r.Context(), db.GetIssueSessionHeadParams{AgentID: task.AgentID, IssueID: task.IssueID})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("could not check issue session history", "task_id", uuidToString(task.ID), "error", err)
		}
		return false
	}
	reason := issueSessionBoundary(task, prev)
	if reason == "" {
		return false
	}
	if prev.RuntimeID == task.RuntimeID && prev.WorkDir.Valid && requestHasClientCapability(r, protocol.DaemonCapabilityCheckoutKeepsWorkV1) {
		resp.PriorWorkDir = prev.WorkDir.String
	}
	// New daemons give a planned handoff notice. Older clients still get
	// the continuity flag and reread the issue instead of trusting deltas.
	resp.IssueSessionRotated = true
	resp.PriorSessionResumeUnavailable = true
	slog.Info("starting a fresh issue session", "task_id", uuidToString(task.ID), "reason", reason, "reuse_workdir", resp.PriorWorkDir != "")
	return true
}
