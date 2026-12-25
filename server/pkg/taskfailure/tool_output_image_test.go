package taskfailure

import "testing"

func TestInvalidToolOutputImage(t *testing.T) {
	t.Parallel()
	for _, msg := range []string{
		`{"error":{"message":"The request contains an invalid or unsupported parameter.","type":"invalid_request_error","param":"input[17].output[3].image_url","code":"invalid_value"}}`,
		` {"error": { "code": "invalid_value", "type": "invalid_request_error", "param": "input[0].output[10].image_url" }} `,
	} {
		if !InvalidToolOutputImage(msg) || InvalidRequestReason(msg) != ReasonAPIInvalidRequest ||
			Classify(msg) != ReasonAPIInvalidRequest {
			t.Errorf("missed tool output rejection %s", msg)
		}
		for _, legacy := range []Reason{"", "agent_error", ReasonAgentUnknown} {
			if got := NormalizeDaemonReason(legacy.String(), msg); got != ReasonAPIInvalidRequest {
				t.Errorf("normalized %q to %q", legacy, got)
			}
		}
		for _, specific := range []Reason{ReasonAgentProviderContentFilter, ReasonTimeout, ReasonAgentProviderCapacityOrRateLimit} {
			if got := NormalizeDaemonReason(specific.String(), msg); got != specific {
				t.Errorf("overwrote %q with %q", specific, got)
			}
		}
	}

	for _, msg := range []string{
		`{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].content[0].image_url"}}`,
		`{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[-1].output[0].image_url"}}`,
		`{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].output[0].image_url.detail"}}`,
		`{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].output[0].text"}}`,
		`{"error":{"type":"invalid_request_error","code":"content_filter","param":"input[1].output[0].image_url"}}`,
		`{"error":{"type":"server_error","code":"invalid_value","param":"input[1].output[0].image_url"}}`,
		`{"error":{"type":"invalid_request_error","code":"invalid_value"},"param":"input[1].output[0].image_url"}`,
		`{"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].output[0].image_url"}`,
		`Example: {"error":{"type":"invalid_request_error","code":"invalid_value","param":"input[1].output[0].image_url"}}`,
	} {
		if InvalidToolOutputImage(msg) || InvalidRequestReason(msg) == ReasonAPIInvalidRequest ||
			Classify(msg) == ReasonAPIInvalidRequest || NormalizeDaemonReason(ReasonAgentUnknown.String(), msg) == ReasonAPIInvalidRequest {
			t.Errorf("misidentified tool output rejection %s", msg)
		}
	}
}
