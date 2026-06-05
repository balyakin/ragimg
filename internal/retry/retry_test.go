package retry

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestRetryableStatusCodes(t *testing.T) {
	retryable := []int{
		http.StatusRequestTimeout,
		http.StatusConflict,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
	}
	for _, code := range retryable {
		if !Retryable(context.Background(), &HTTPStatusError{StatusCode: code}) {
			t.Fatalf("status %d should be retryable", code)
		}
	}
	if Retryable(context.Background(), &HTTPStatusError{StatusCode: http.StatusUnauthorized}) {
		t.Fatal("authentication errors must not be retryable")
	}
}

func TestRetryableDeadlineDependsOnParentCancellation(t *testing.T) {
	if !Retryable(context.Background(), context.DeadlineExceeded) {
		t.Fatal("deadline exceeded should be retryable when parent is active")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if Retryable(ctx, context.DeadlineExceeded) {
		t.Fatal("deadline exceeded must not be retryable after parent cancellation")
	}
}

func TestRetryableRejectsGenericError(t *testing.T) {
	if Retryable(context.Background(), errors.New("permanent")) {
		t.Fatal("generic errors must not be retryable")
	}
}
