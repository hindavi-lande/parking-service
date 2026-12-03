package notify

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// deadlineContext is a context whose deadline fires when the test says so. It
// keeps the timeout test deterministic: the send function is already running
// when Done closes, and Err reports context.DeadlineExceeded.
type deadlineContext struct {
	done chan struct{}
	once sync.Once
}

func newDeadlineContext() *deadlineContext {
	return &deadlineContext{done: make(chan struct{})}
}

func (c *deadlineContext) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func (c *deadlineContext) Done() <-chan struct{} {
	return c.done
}

func (c *deadlineContext) Value(key any) any {
	return nil
}

func (c *deadlineContext) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func (c *deadlineContext) expire() {
	c.once.Do(func() { close(c.done) })
}

func TestRunWithContextReturnsDeadlineExceededWhenSendBlocks(t *testing.T) {
	ctx := newDeadlineContext()
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	result := make(chan error, 1)
	go func() {
		result <- runWithContext(ctx, func() error {
			close(started)
			<-ctx.Done()
			<-release
			return nil
		})
	}()

	<-started
	ctx.expire()

	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("runWithContext did not return after the deadline")
	}
}
