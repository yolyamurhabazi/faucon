package outbox

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"
)

type Worker struct {
	repository  Repository
	publisher   Publisher
	workerID    string
	lease       time.Duration
	maxAttempts int
}

func NewWorker(repository Repository, publisher Publisher, workerID string, lease time.Duration, maxAttempts int) (*Worker, error) {
	workerID = strings.TrimSpace(workerID)
	if repository == nil || publisher == nil || workerID == "" || lease < time.Second || maxAttempts < 1 || maxAttempts > 100 {
		return nil, fmt.Errorf("invalid outbox worker configuration")
	}
	return &Worker{repository: repository, publisher: publisher, workerID: workerID, lease: lease, maxAttempts: maxAttempts}, nil
}

func (worker *Worker) RunBatch(ctx context.Context, limit int) (BatchResult, error) {
	if limit < 1 || limit > 500 {
		return BatchResult{}, fmt.Errorf("invalid outbox batch size")
	}
	events, err := worker.repository.Claim(ctx, worker.workerID, limit, worker.lease)
	if err != nil {
		return BatchResult{}, err
	}
	result := BatchResult{Claimed: len(events)}
	for _, event := range events {
		if err := worker.publisher.Publish(ctx, event); err != nil {
			terminal := event.Attempts >= worker.maxAttempts
			if markErr := worker.repository.MarkFailed(ctx, event.ID, worker.workerID, err.Error(), retryDelay(event.Attempts), terminal); markErr != nil {
				return result, markErr
			}
			if terminal {
				result.Failed++
			} else {
				result.Retried++
			}
			continue
		}
		if err := worker.repository.MarkPublished(ctx, event.ID, worker.workerID); err != nil {
			return result, err
		}
		result.Published++
	}
	return result, nil
}

func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	seconds := math.Pow(2, float64(min(attempt, 9)))
	delay := time.Duration(seconds) * time.Second
	if delay > 5*time.Minute {
		return 5 * time.Minute
	}
	return delay
}
