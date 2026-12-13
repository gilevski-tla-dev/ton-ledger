package telegram

import (
	"context"
	"sync"
)

// Each chat always uses the same worker. A bounded queue applies backpressure
// without spawning a new goroutine for every incoming message.
type queues struct {
	jobs [8]chan func()
	wg   sync.WaitGroup
}

func newQueues(ctx context.Context) *queues {
	q := &queues{}
	for i := range q.jobs {
		jobs := make(chan func(), 16)
		q.jobs[i] = jobs
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				job()
			}
		}()
	}
	return q
}

func (q *queues) submit(ctx context.Context, chatID int64, job func()) {
	select {
	case q.jobs[uint64(chatID)%uint64(len(q.jobs))] <- job:
	case <-ctx.Done():
	}
}

// close runs after the SDK stops dispatching updates.
func (q *queues) close() {
	for _, jobs := range q.jobs {
		close(jobs)
	}
	q.wg.Wait()
}
