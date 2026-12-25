package service

import (
	"os"
	"strconv"
)

// IssueSessionPolicyEnabled is opt-in for self-hosted installations.
func IssueSessionPolicyEnabled() bool {
	enabled, _ := strconv.ParseBool(os.Getenv("MULTICA_ISSUE_SESSION_POLICY"))
	return enabled
}
