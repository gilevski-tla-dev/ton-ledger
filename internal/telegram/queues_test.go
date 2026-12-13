package telegram

import (
	"context"
	"testing"
	"time"
)

func TestQueuesPreserveChatOrderAndAllowParallelChats(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	q := newQueues(ctx)
	defer q.close()
	defer cancel()

	release := make(chan struct{})
	events := make(chan string, 3)
	q.submit(ctx, 42, func() {
		select {
		case <-release:
			events <- "language changed"
		case <-ctx.Done():
		}
	})
	q.submit(ctx, 42, func() { events <- "help" })
	q.submit(ctx, 43, func() { events <- "other chat" })
	for _, want := range []string{"other chat", "language changed", "help"} {
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			if got == "other chat" {
				close(release)
			}
		case <-ctx.Done():
			t.Fatal("queue blocked")
		}
	}
}

func TestCancellationReleasesFullQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	q := newQueues(ctx)
	defer q.close()
	defer cancel()
	started := make(chan struct{})
	q.submit(ctx, 1, func() {
		close(started)
		<-ctx.Done()
	})
	<-started
	for range cap(q.jobs[1]) {
		q.submit(ctx, 1, func() { t.Error("job ran after shutdown") })
	}
	cancel()
	q.submit(ctx, 1, func() { t.Error("accepted a job after shutdown") })
}
