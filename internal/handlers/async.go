package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	apierrors "github.com/lcmaerz/1min-proxy/internal/errors"
	"github.com/lcmaerz/1min-proxy/internal/onemin"
)

const featurePollInterval = time.Second

var (
	errResultTimeout   = errors.New("upstream job timed out")
	errResultFailed    = errors.New("upstream job failed")
	errResultMissingID = errors.New("upstream response missing result id")
)

type resultHTTPError struct {
	status int
	body   []byte
}

func (e *resultHTTPError) Error() string {
	return fmt.Sprintf("upstream result request returned %d", e.status)
}

// waitForFeatureResult polls GET /api/results/{uuid} until the job reports
// SUCCESS, a result is present, FAILURE occurs, or the timeout elapses.
func waitForFeatureResult(ctx context.Context, deps Dependencies, apiKey string, record onemin.AIRecord, timeout time.Duration) (onemin.AIRecord, error) {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	deadline := time.Now().Add(timeout)
	for {
		if resultReady(record) {
			return record, nil
		}
		if strings.EqualFold(record.Status, "FAILURE") {
			return record, errResultFailed
		}
		if time.Now().After(deadline) {
			return record, errResultTimeout
		}
		if strings.TrimSpace(record.UUID) == "" {
			return record, errResultMissingID
		}
		select {
		case <-ctx.Done():
			return record, ctx.Err()
		case <-time.After(featurePollInterval):
		}
		result, status, raw, err := deps.OneMin.Result(ctx, apiKey, record.UUID)
		if err != nil {
			return record, err
		}
		if status >= 400 {
			return record, &resultHTTPError{status: status, body: raw}
		}
		record = result.AIRecord
	}
}

func resultReady(record onemin.AIRecord) bool {
	if strings.EqualFold(record.Status, "SUCCESS") {
		return true
	}
	return len(extractResultPaths(record.AIRecordDetail.ResultObject)) > 0
}

func writeResultError(w http.ResponseWriter, err error) {
	var httpErr *resultHTTPError
	switch {
	case errors.As(err, &httpErr):
		apierrors.WriteUpstreamMapped(w, httpErr.status, httpErr.body)
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, errResultTimeout):
		apierrors.Write(w, http.StatusGatewayTimeout, "Upstream job timed out", "api_error", "")
	default:
		apierrors.Write(w, http.StatusBadGateway, "Failed upstream request", "api_error", "")
	}
}
