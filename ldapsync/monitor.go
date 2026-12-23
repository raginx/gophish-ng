package ldapsync

import (
	"context"
	"sync"
	"time"

	log "github.com/raginx/gophish-ng/logger"
	"github.com/raginx/gophish-ng/models"
)

// managerPollInterval is how often the manager scans for newly created or
// deleted sync mappings, matching the IMAP monitor's 10s discovery loop.
const managerPollInterval = 10 * time.Second

// Monitor is a background worker that periodically synchronizes
// LDAP-managed groups. It follows the same shape as imap/monitor.go: a
// manager goroutine discovers enabled sync mappings and spawns one worker
// goroutine per mapping, each running on that mapping's own interval.
type Monitor struct {
	cancel func()

	// mu guards running, which is written by the manager (when it starts a
	// worker) and by each worker goroutine (when it exits).
	mu      sync.Mutex
	running map[int64]struct{} // ids of mappings with a live worker

	// list and work are the manager's two dependencies. They are fields so
	// tests can drive the manager without a database or a directory.
	list func() ([]models.LDAPGroupSync, error)
	work func(ctx context.Context, id int64)
}

// NewMonitor returns a new, unstarted Monitor.
func NewMonitor() *Monitor {
	return &Monitor{
		running: make(map[int64]struct{}),
		list:    models.GetAllEnabledLDAPGroupSyncs,
		work:    worker,
	}
}

// Start launches the LDAP sync monitor manager.
func (m *Monitor) Start() error {
	log.Info("Starting LDAP sync monitor manager")
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	go m.start(ctx)
	return nil
}

// Shutdown gracefully stops the monitor manager.
func (m *Monitor) Shutdown() error {
	log.Info("Shutting down LDAP sync monitor manager")
	if m.cancel != nil {
		m.cancel()
	}
	return nil
}

// start discovers enabled sync mappings and ensures exactly one worker
// goroutine is running per mapping id.
func (m *Monitor) start(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			m.scan(ctx)
			time.Sleep(managerPollInterval)
		}
	}
}

// scan runs one discovery pass: it starts a worker for every enabled mapping
// that does not currently have one.
func (m *Monitor) scan(ctx context.Context) {
	syncs, err := m.list()
	if err != nil {
		log.Error(err)
		return
	}
	for _, s := range syncs {
		if !m.claim(s.Id) {
			continue
		}
		log.Info("Starting new LDAP sync worker for mapping ", s.Id)
		go func(id int64) {
			// A worker exits when its mapping is disabled or deleted.
			// Releasing the id lets a later scan start a fresh worker if
			// the mapping is re-enabled, without restarting Gophish.
			defer m.release(id)
			m.work(ctx, id)
		}(s.Id)
	}
}

// claim marks a mapping as having a worker. It returns false when a worker
// for that mapping is already running.
func (m *Monitor) claim(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.running[id]; ok {
		return false
	}
	m.running[id] = struct{}{}
	return true
}

// release records that the worker for a mapping has exited.
func (m *Monitor) release(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.running, id)
}

// isRunning reports whether a worker is currently registered for a mapping.
func (m *Monitor) isRunning(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.running[id]
	return ok
}

// worker continuously synchronizes a single mapping until it is deleted or
// disabled, or the context is cancelled. It re-reads the mapping each cycle
// so configuration/interval changes take effect without a restart.
func worker(ctx context.Context, id int64) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			s, err := models.GetLDAPGroupSyncByID(id)
			if err != nil {
				log.Info("LDAP sync mapping ", id, " seems to have been deleted. Stopping its worker.")
				return
			}
			if !s.Enabled {
				// Disabled: stop this worker. The manager will relaunch it
				// if it is re-enabled.
				log.Info("LDAP sync mapping ", id, " is disabled. Stopping its worker.")
				return
			}

			if _, serr := Sync(&s); serr != nil {
				// Error is already recorded on the mapping by Sync; log and
				// continue so transient directory outages self-heal.
				log.Errorf("LDAP sync for mapping %d failed: %s", id, serr.Error())
			}

			freq := s.SyncFreq
			if freq < models.MinLDAPSyncFreq {
				freq = models.DefaultLDAPSyncFreq
			}
			sleep := time.Duration(freq) * time.Second

			// Sleep in short slices so cancellation/disable is responsive.
			deadline := time.Now().Add(sleep)
			for time.Now().Before(deadline) {
				select {
				case <-ctx.Done():
					return
				default:
					time.Sleep(managerPollInterval)
				}
			}
		}
	}
}
