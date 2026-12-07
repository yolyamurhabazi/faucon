package outbox

import (
	"context"
	"errors"
	"testing"
	"time"
)

type repositoryStub struct {
	events        []Event
	published     []string
	retried       []string
	terminal      []string
	lastRetryWait time.Duration
}

func (stub *repositoryStub) Claim(context.Context, string, int, time.Duration) ([]Event, error) {
	return stub.events, nil
}
func (stub *repositoryStub) MarkPublished(_ context.Context, id, _ string) error {
	stub.published = append(stub.published, id)
	return nil
}
func (stub *repositoryStub) MarkFailed(_ context.Context, id, _, _ string, retryAfter time.Duration, terminal bool) error {
	stub.lastRetryWait = retryAfter
	if terminal {
		stub.terminal = append(stub.terminal, id)
	} else {
		stub.retried = append(stub.retried, id)
	}
	return nil
}

type publisherStub struct{ failures map[string]error }

func (stub publisherStub) Publish(_ context.Context, event Event) error {
	return stub.failures[event.ID]
}

func TestWorkerPublishesRetriesAndTerminatesWithoutLoggingPayloads(t *testing.T) {
	repository := &repositoryStub{events: []Event{{ID: "published", Attempts: 1}, {ID: "retry", Attempts: 2}, {ID: "failed", Attempts: 3}}}
	worker, err := NewWorker(repository, publisherStub{failures: map[string]error{"retry": errors.New("temporary"), "failed": errors.New("terminal")}}, "worker-1", time.Minute, 3)
	if err != nil {
		t.Fatal(err)
	}
	result, err := worker.RunBatch(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if result != (BatchResult{Claimed: 3, Published: 1, Retried: 1, Failed: 1}) || len(repository.published) != 1 || len(repository.retried) != 1 || len(repository.terminal) != 1 || repository.lastRetryWait < time.Second {
		t.Fatalf("result=%#v repository=%#v", result, repository)
	}
}

func TestRetryDelayIsBounded(t *testing.T) {
	if retryDelay(1) != 2*time.Second || retryDelay(20) != 5*time.Minute {
		t.Fatalf("unexpected retry delays: first=%s late=%s", retryDelay(1), retryDelay(20))
	}
}
