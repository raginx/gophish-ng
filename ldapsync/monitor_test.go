package ldapsync

import (
	"context"
	"testing"
	"time"

	"github.com/raginx/gophish-ng/models"
)

// waitFor polls cond until it is true or the timeout expires.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// newTestMonitor returns a Monitor whose mapping list and worker body are
// controlled by the test. started receives a mapping id each time a worker
// is launched; a worker runs until its entry in stop is closed.
func newTestMonitor(enabled *[]models.LDAPGroupSync, stop func(id int64) <-chan struct{}) (*Monitor, chan int64) {
	started := make(chan int64, 16)
	m := NewMonitor()
	m.list = func() ([]models.LDAPGroupSync, error) { return *enabled, nil }
	m.work = func(ctx context.Context, id int64) {
		started <- id
		select {
		case <-stop(id):
		case <-ctx.Done():
		}
	}
	return m, started
}

// A mapping that is disabled (its worker exits) and later re-enabled must get
// a new worker on the next scan, without restarting the process.
func TestMonitorRestartsWorkerAfterReenable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	enabled := []models.LDAPGroupSync{{Id: 7, Enabled: true}}
	stop := make(chan struct{})
	m, started := newTestMonitor(&enabled, func(int64) <-chan struct{} { return stop })

	m.scan(ctx)
	if id := <-started; id != 7 {
		t.Fatalf("expected worker for mapping 7, got %d", id)
	}

	// Disable: the mapping leaves the enabled list and its worker exits.
	enabled = nil
	close(stop)
	waitFor(t, "worker 7 to be released", func() bool { return !m.isRunning(7) })

	m.scan(ctx)
	select {
	case id := <-started:
		t.Fatalf("no worker expected while disabled, got one for mapping %d", id)
	default:
	}

	// Re-enable: the next scan must start a fresh worker.
	stop = make(chan struct{})
	enabled = []models.LDAPGroupSync{{Id: 7, Enabled: true}}
	m.scan(ctx)
	select {
	case id := <-started:
		if id != 7 {
			t.Fatalf("expected worker for mapping 7, got %d", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("re-enabled mapping did not get a new worker")
	}
	close(stop)
}

// Repeated scans must not start a second worker for a mapping whose worker
// is still running.
func TestMonitorSingleWorkerPerMapping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	enabled := []models.LDAPGroupSync{{Id: 3, Enabled: true}, {Id: 4, Enabled: true}}
	stop := make(chan struct{})
	defer close(stop)
	m, started := newTestMonitor(&enabled, func(int64) <-chan struct{} { return stop })

	m.scan(ctx)
	m.scan(ctx)
	m.scan(ctx)

	seen := map[int64]int{}
	for i := 0; i < 2; i++ {
		select {
		case id := <-started:
			seen[id]++
		case <-time.After(2 * time.Second):
			t.Fatalf("expected two workers, saw %v", seen)
		}
	}
	select {
	case id := <-started:
		t.Fatalf("duplicate worker started for mapping %d", id)
	case <-time.After(50 * time.Millisecond):
	}
	if seen[3] != 1 || seen[4] != 1 {
		t.Fatalf("expected one worker each for mappings 3 and 4, saw %v", seen)
	}
}

// A worker that exits because the monitor is shutting down is released too.
func TestMonitorReleasesWorkersOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	enabled := []models.LDAPGroupSync{{Id: 9, Enabled: true}}
	never := make(chan struct{})
	m, started := newTestMonitor(&enabled, func(int64) <-chan struct{} { return never })

	m.scan(ctx)
	<-started
	if !m.isRunning(9) {
		t.Fatal("worker 9 should be registered while running")
	}
	cancel()
	waitFor(t, "worker 9 to be released after cancel", func() bool { return !m.isRunning(9) })
}
