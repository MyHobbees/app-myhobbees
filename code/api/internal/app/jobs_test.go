package app

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"
)

func schedulerEvent(secret string) string {
	headers := "{}"
	if secret != "" {
		quoted, _ := json.Marshal(secret)
		headers = `{"x-jobs-secret":` + string(quoted) + `}`
	}
	return `{"version":"2.0","routeKey":"POST /v1/internal/jobs/progress-reminders","rawPath":"/v1/internal/jobs/progress-reminders","rawQueryString":"","headers":` + headers +
		`,"requestContext":{"domainName":"scheduler.internal","http":{"method":"POST","path":"/v1/internal/jobs/progress-reminders","protocol":"HTTP/1.1","sourceIp":"127.0.0.1"}},"isBase64Encoded":false}`
}

func invokeJob(t *testing.T, secret string) events.APIGatewayV2HTTPResponse {
	t.Helper()
	var ev events.APIGatewayV2HTTPRequest
	if err := json.Unmarshal([]byte(schedulerEvent(secret)), &ev); err != nil {
		t.Fatalf("unmarshal synthetic event: %v", err)
	}
	res, err := httpadapter.NewV2(New()).ProxyWithContext(context.Background(), ev)
	if err != nil {
		t.Fatalf("proxy: %v", err)
	}
	return res
}

func TestProgressRemindersJobDisabledWithoutSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	t.Setenv("JOBS_SECRET", "")
	if res := invokeJob(t, "anything"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", res.StatusCode)
	}
}

func TestProgressRemindersJobRejectsBadSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	t.Setenv("JOBS_SECRET", "s3cret-for-jobs")
	for name, header := range map[string]string{"missing": "", "wrong": "nope", "prefix": "s3cret"} {
		t.Run(name, func(t *testing.T) {
			if res := invokeJob(t, header); res.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", res.StatusCode)
			}
		})
	}
}

func TestProgressRemindersJobRunsFromSchedulerEvent(t *testing.T) {
	settingsTestPool(t)
	t.Setenv("JOBS_SECRET", "s3cret-for-jobs")
	res := invokeJob(t, "s3cret-for-jobs")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body %s", res.StatusCode, res.Body)
	}
	var summary map[string]any
	if err := json.Unmarshal([]byte(res.Body), &summary); err != nil {
		t.Fatalf("body %q: %v", res.Body, err)
	}
	for _, k := range []string{"streak", "tutorial", "failed", "more"} {
		if _, ok := summary[k]; !ok {
			t.Fatalf("summary %v lacks %q", summary, k)
		}
	}
}
