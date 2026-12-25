package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// The ordinary failure notification already goes to subscribers. This
// delayed check is local to the server and never posts or requeues work.
func monitorStalledIssues(ctx context.Context, q *db.Queries) {
	seen := make(map[pgtype.UUID]bool)
	runPeriodicSweep(ctx, time.Minute, func() {
		check, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		rows, err := q.ListStalledIssueFailures(check)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("issue stall check failed", "error", err)
			}
			return
		}
		seen = reportStalledIssues(rows, seen, func(row db.ListStalledIssueFailuresRow) {
			slog.Warn("issue still in progress five minutes after a failed run; check the run before retrying",
				"workspace_id", util.UUIDToString(row.WorkspaceID), "issue_id", util.UUIDToString(row.IssueID),
				"agent_id", util.UUIDToString(row.AgentID), "task_id", util.UUIDToString(row.TaskID))
		})
	})
}

func reportStalledIssues(rows []db.ListStalledIssueFailuresRow, seen map[pgtype.UUID]bool, report func(db.ListStalledIssueFailuresRow)) map[pgtype.UUID]bool {
	next := make(map[pgtype.UUID]bool, len(rows))
	for _, row := range rows {
		if !seen[row.TaskID] {
			report(row)
		}
		next[row.TaskID] = true
	}
	return next
}
