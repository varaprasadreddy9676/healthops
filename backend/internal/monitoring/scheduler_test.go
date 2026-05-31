package monitoring

import (
	"context"
	"errors"
	"log"
	"sync"
	"testing"
	"time"
)

type schedulerTestExecutor struct{}

func init() { RegisterCheckExecutor(schedulerTestExecutor{}) }

func (schedulerTestExecutor) Type() string { return "scheduler-test" }

func (schedulerTestExecutor) ApplyDefaults(*CheckConfig) {}

func (schedulerTestExecutor) Validate(*CheckConfig, *Config) error { return nil }

func (schedulerTestExecutor) Execute(ctx context.Context, _ *Runner, check CheckConfig, _ *CheckResult) error {
	switch check.Target {
	case "fail":
		return errors.New("scheduler test failure")
	case "slow":
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			return nil
		}
	default:
		return nil
	}
}

// MockStore for testing
type mockStore struct {
	mu     sync.Mutex
	state  State
	closed bool
}

func newMockStore(checks []CheckConfig) *mockStore {
	return &mockStore{
		state: State{
			Checks:  checks,
			Results: []CheckResult{},
		},
	}
}

func (m *mockStore) Snapshot() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	checks := make([]CheckConfig, len(m.state.Checks))
	copy(checks, m.state.Checks)
	s := m.state
	s.Checks = checks
	return s
}

func (m *mockStore) DashboardSnapshot() DashboardSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return DashboardSnapshot{
		State:   m.state,
		Summary: buildSummary(m.state.Checks, m.state.Results, &m.state.LastRunAt),
	}
}

func (m *mockStore) Update(mutator func(*State) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return mutator(&m.state)
}

func (m *mockStore) ReplaceChecks(checks []CheckConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.Checks = checks
	return nil
}

func (m *mockStore) UpsertCheck(check CheckConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Update existing or append
	found := false
	for i, c := range m.state.Checks {
		if c.ID == check.ID {
			m.state.Checks[i] = check
			found = true
			break
		}
	}
	if !found {
		m.state.Checks = append(m.state.Checks, check)
	}
	return nil
}

func (m *mockStore) DeleteCheck(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	checks := make([]CheckConfig, 0, len(m.state.Checks))
	for _, c := range m.state.Checks {
		if c.ID != id {
			checks = append(checks, c)
		}
	}
	m.state.Checks = checks
	return nil
}

func (m *mockStore) AppendResults(results []CheckResult, retentionDays int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.Results = append(m.state.Results, results...)
	pruneResults(&m.state.Results, retentionDays)
	return nil
}

func (m *mockStore) SetLastRun(t time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.LastRunAt = t
	return nil
}

func waitForSchedulerResults(t *testing.T, store *mockStore, checkID string, want int, timeout time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		count := countSchedulerResults(store, checkID)
		if count >= want {
			return count
		}
		time.Sleep(25 * time.Millisecond)
	}
	return countSchedulerResults(store, checkID)
}

func countSchedulerResults(store *mockStore, checkID string) int {
	state := store.Snapshot()
	count := 0
	for _, result := range state.Results {
		if result.CheckID == checkID {
			count++
		}
	}
	return count
}

// Test per-check interval scheduling
func TestCheckScheduler_PerCheckIntervals(t *testing.T) {
	tests := []struct {
		name              string
		checks            []CheckConfig
		expectedRunCounts map[string]int // How many times each check should run
		duration          time.Duration
	}{
		{
			name: "different intervals",
			checks: []CheckConfig{
				{
					ID:              "fast-check",
					Name:            "Fast Check",
					Type:            "scheduler-test",
					Target:          "pass",
					IntervalSeconds: 1,
					Enabled:         boolPtr(true),
				},
				{
					ID:              "slow-check",
					Name:            "Slow Check",
					Type:            "scheduler-test",
					Target:          "pass",
					IntervalSeconds: 3,
					Enabled:         boolPtr(true),
				},
			},
			expectedRunCounts: map[string]int{
				"fast-check": 4, // Initial + 3 more in 3 seconds (1s interval)
				"slow-check": 2, // Initial + 1 more in 3 seconds (3s interval)
			},
			duration: 3 * time.Second,
		},
		{
			name: "default interval fallback",
			checks: []CheckConfig{
				{
					ID:      "default-check",
					Name:    "Default Check",
					Type:    "scheduler-test",
					Target:  "pass",
					Enabled: boolPtr(true),
					// IntervalSeconds not set, should use default
				},
			},
			expectedRunCounts: map[string]int{
				"default-check": 1, // Should run ~1 time with default interval
			},
			duration: 2 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newMockStore(tt.checks)
			cfg := &Config{
				CheckIntervalSeconds: 60, // Default interval
				Workers:              1,
			}
			runner := NewRunner(cfg, store)
			logger := log.New(log.Default().Writer(), "", log.Flags())

			scheduler := NewCheckScheduler(cfg, store, runner, logger)
			scheduler.Start()
			defer scheduler.Stop()

			// Wait for checks to run
			time.Sleep(tt.duration)

			// Verify run counts
			state := store.Snapshot()
			runCounts := make(map[string]int)
			for _, result := range state.Results {
				runCounts[result.CheckID]++
			}

			for checkID, expectedCount := range tt.expectedRunCounts {
				actualCount := runCounts[checkID]
				// Allow some tolerance for timing
				if actualCount < expectedCount-1 || actualCount > expectedCount+1 {
					t.Errorf("Check %s: expected ~%d runs, got %d", checkID, expectedCount, actualCount)
				}
			}
		})
	}
}

// Test retry logic on failure
func TestCheckScheduler_RetryLogic(t *testing.T) {
	tests := []struct {
		name             string
		check            CheckConfig
		retryCount       int
		retryDelay       int
		expectedAttempts int
		shouldSucceed    bool
	}{
		{
			name: "no retries",
			check: CheckConfig{
				ID:              "no-retry",
				Name:            "No Retry",
				Type:            "scheduler-test",
				Target:          "fail",
				IntervalSeconds: 10,
				RetryCount:      0,
				Enabled:         boolPtr(true),
			},
			retryCount:       0,
			retryDelay:       1,
			expectedAttempts: 1, // Just initial attempt
			shouldSucceed:    false,
		},
		{
			name: "with retries",
			check: CheckConfig{
				ID:                "with-retry",
				Name:              "With Retry",
				Type:              "scheduler-test",
				Target:            "fail",
				IntervalSeconds:   10,
				RetryCount:        2,
				RetryDelaySeconds: 1,
				Enabled:           boolPtr(true),
			},
			retryCount:       2,
			retryDelay:       1,
			expectedAttempts: 3, // Initial + 2 retries
			shouldSucceed:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newMockStore([]CheckConfig{tt.check})
			cfg := &Config{
				CheckIntervalSeconds: 60,
				Workers:              1,
			}
			runner := NewRunner(cfg, store)
			logger := log.New(log.Default().Writer(), "", log.Flags())

			scheduler := NewCheckScheduler(cfg, store, runner, logger)
			scheduler.Start()

			// Wait for initial attempt + retries
			expectedDuration := time.Duration(tt.retryCount*tt.retryDelay) * time.Second
			time.Sleep(expectedDuration + 2*time.Second)

			scheduler.Stop()

			// Count attempts
			state := store.Snapshot()
			attempts := 0
			for _, result := range state.Results {
				if result.CheckID == tt.check.ID {
					attempts++
				}
			}

			if attempts < tt.expectedAttempts-1 || attempts > tt.expectedAttempts+1 {
				t.Errorf("Expected %d attempts, got %d", tt.expectedAttempts, attempts)
			}
		})
	}
}

// Test cooldown after failures
func TestCheckScheduler_Cooldown(t *testing.T) {
	check := CheckConfig{
		ID:                "cooldown-check",
		Name:              "Cooldown Check",
		Type:              "scheduler-test",
		Target:            "fail",
		IntervalSeconds:   1,
		RetryCount:        1,
		RetryDelaySeconds: 1,
		CooldownSeconds:   5,
		Enabled:           boolPtr(true),
	}

	store := newMockStore([]CheckConfig{check})
	cfg := &Config{
		CheckIntervalSeconds: 60,
		Workers:              1,
	}
	runner := NewRunner(cfg, store)
	logger := log.New(log.Default().Writer(), "", log.Flags())

	scheduler := NewCheckScheduler(cfg, store, runner, logger)
	scheduler.Start()

	// Wait for initial attempt + retry + cooldown setup
	time.Sleep(4 * time.Second)

	// Get attempt count after first round
	state := store.Snapshot()
	initialAttempts := len(state.Results)

	// Wait through cooldown period
	time.Sleep(6 * time.Second)

	// Check if new attempts were made during cooldown
	state = store.Snapshot()
	finalAttempts := len(state.Results)

	// Should have minimal new attempts during cooldown
	// (exactly 2: initial + retry, then cooldown prevents more)
	if finalAttempts > initialAttempts+2 {
		t.Errorf("Too many attempts during cooldown: initial=%d, final=%d", initialAttempts, finalAttempts)
	}

	scheduler.Stop()
}

// Test graceful shutdown
func TestCheckScheduler_GracefulShutdown(t *testing.T) {
	check := CheckConfig{
		ID:              "shutdown-check",
		Name:            "Shutdown Check",
		Type:            "scheduler-test",
		Target:          "slow",
		TimeoutSeconds:  10, // Long timeout to test interruption
		IntervalSeconds: 1,
		Enabled:         boolPtr(true),
	}

	store := newMockStore([]CheckConfig{check})
	cfg := &Config{
		CheckIntervalSeconds: 60,
		Workers:              1,
	}
	runner := NewRunner(cfg, store)
	logger := log.New(log.Default().Writer(), "", log.Flags())

	scheduler := NewCheckScheduler(cfg, store, runner, logger)
	scheduler.Start()

	// Let it start
	time.Sleep(500 * time.Millisecond)

	// Stop should be graceful
	start := time.Now()
	scheduler.Stop()
	duration := time.Since(start)

	// Should stop quickly (not wait for long timeout)
	if duration > 2*time.Second {
		t.Errorf("Stop took too long: %v", duration)
	}

	// Verify schedules are cleaned up
	scheduler.mu.Lock()
	scheduleCount := len(scheduler.schedules)
	scheduler.mu.Unlock()

	if scheduleCount != 0 {
		t.Errorf("Expected 0 schedules after stop, got %d", scheduleCount)
	}
}

func TestCheckScheduler_StopStartRecreatesContext(t *testing.T) {
	check := CheckConfig{
		ID:              "restart-check",
		Name:            "Restart Check",
		Type:            "scheduler-test",
		Target:          "pass",
		IntervalSeconds: 60,
		Enabled:         boolPtr(true),
	}

	store := newMockStore([]CheckConfig{check})
	cfg := &Config{CheckIntervalSeconds: 60, Workers: 1}
	runner := NewRunner(cfg, store)
	scheduler := NewCheckScheduler(cfg, store, runner, log.New(log.Default().Writer(), "", log.Flags()))

	scheduler.Start()
	if got := waitForSchedulerResults(t, store, check.ID, 1, time.Second); got < 1 {
		t.Fatalf("expected initial run before stop, got %d", got)
	}
	scheduler.Stop()

	scheduler.Start()
	defer scheduler.Stop()
	if got := waitForSchedulerResults(t, store, check.ID, 2, time.Second); got < 2 {
		t.Fatalf("expected scheduler to run again after restart, got %d", got)
	}
}

func TestCheckScheduler_RemoveScheduleCancelsLoop(t *testing.T) {
	check := CheckConfig{
		ID:              "remove-check",
		Name:            "Remove Check",
		Type:            "scheduler-test",
		Target:          "pass",
		IntervalSeconds: 1,
		Enabled:         boolPtr(true),
	}

	store := newMockStore([]CheckConfig{check})
	cfg := &Config{CheckIntervalSeconds: 60, Workers: 1}
	runner := NewRunner(cfg, store)
	scheduler := NewCheckScheduler(cfg, store, runner, log.New(log.Default().Writer(), "", log.Flags()))
	scheduler.Start()
	defer scheduler.Stop()

	if got := waitForSchedulerResults(t, store, check.ID, 1, time.Second); got < 1 {
		t.Fatalf("expected initial run before remove, got %d", got)
	}
	store.DeleteCheck(check.ID)
	scheduler.RemoveSchedule(check.ID)

	afterRemove := countSchedulerResults(store, check.ID)
	time.Sleep(1200 * time.Millisecond)
	if got := countSchedulerResults(store, check.ID); got != afterRemove {
		t.Fatalf("expected removed schedule to stop at %d results, got %d", afterRemove, got)
	}
}

func TestCheckScheduler_UpsertScheduleReplacesExistingLoop(t *testing.T) {
	check := CheckConfig{
		ID:              "upsert-check",
		Name:            "Upsert Check",
		Type:            "scheduler-test",
		Target:          "pass",
		IntervalSeconds: 1,
		Enabled:         boolPtr(true),
	}

	store := newMockStore([]CheckConfig{check})
	cfg := &Config{CheckIntervalSeconds: 60, Workers: 1}
	runner := NewRunner(cfg, store)
	scheduler := NewCheckScheduler(cfg, store, runner, log.New(log.Default().Writer(), "", log.Flags()))
	scheduler.Start()
	defer scheduler.Stop()

	if got := waitForSchedulerResults(t, store, check.ID, 1, time.Second); got < 1 {
		t.Fatalf("expected initial run before upsert, got %d", got)
	}

	for i := 0; i < 5; i++ {
		store.UpsertCheck(check)
		scheduler.UpsertSchedule(check)
	}
	time.Sleep(300 * time.Millisecond)
	baseline := countSchedulerResults(store, check.ID)

	time.Sleep(2200 * time.Millisecond)
	delta := countSchedulerResults(store, check.ID) - baseline
	if delta > 3 {
		t.Fatalf("upsert leaked duplicate loops: got %d interval runs after replacement", delta)
	}
}

// Test config change rescheduling
func TestCheckScheduler_RescheduleOnConfigChange(t *testing.T) {
	initialChecks := []CheckConfig{
		{
			ID:              "check1",
			Name:            "Check 1",
			Type:            "scheduler-test",
			Target:          "pass",
			IntervalSeconds: 5,
			Enabled:         boolPtr(true),
		},
	}

	store := newMockStore(initialChecks)
	cfg := &Config{
		CheckIntervalSeconds: 60,
		Workers:              1,
	}
	runner := NewRunner(cfg, store)
	logger := log.New(log.Default().Writer(), "", log.Flags())

	scheduler := NewCheckScheduler(cfg, store, runner, logger)
	scheduler.Start()
	defer scheduler.Stop()

	// Verify initial schedule exists
	scheduler.mu.Lock()
	initialScheduleCount := len(scheduler.schedules)
	_, hasCheck1 := scheduler.schedules["check1"]
	scheduler.mu.Unlock()

	if initialScheduleCount != 1 || !hasCheck1 {
		t.Errorf("Expected 1 schedule for check1, got %d schedules, hasCheck1=%v", initialScheduleCount, hasCheck1)
	}

	// Add new check
	newCheck := CheckConfig{
		ID:              "check2",
		Name:            "Check 2",
		Type:            "scheduler-test",
		Target:          "pass",
		IntervalSeconds: 3,
		Enabled:         boolPtr(true),
	}
	store.UpsertCheck(newCheck)

	// Trigger reschedule
	scheduler.RescheduleAll()

	// Verify new schedule exists
	scheduler.mu.Lock()
	newScheduleCount := len(scheduler.schedules)
	_, hasCheck2 := scheduler.schedules["check2"]
	scheduler.mu.Unlock()

	if newScheduleCount != 2 || !hasCheck2 {
		t.Errorf("Expected 2 schedules including check2, got %d schedules, hasCheck2=%v", newScheduleCount, hasCheck2)
	}

	// Delete check
	store.DeleteCheck("check1")
	scheduler.RescheduleAll()

	// Verify schedule is removed
	scheduler.mu.Lock()
	finalScheduleCount := len(scheduler.schedules)
	_, stillHasCheck1 := scheduler.schedules["check1"]
	scheduler.mu.Unlock()

	if finalScheduleCount != 1 || stillHasCheck1 {
		t.Errorf("Expected 1 schedule without check1, got %d schedules, stillHasCheck1=%v", finalScheduleCount, stillHasCheck1)
	}
}

// Test disabled checks are not scheduled
func TestCheckScheduler_DisabledChecksNotScheduled(t *testing.T) {
	checks := []CheckConfig{
		{
			ID:              "enabled-check",
			Name:            "Enabled Check",
			Type:            "scheduler-test",
			Target:          "pass",
			IntervalSeconds: 1,
			Enabled:         boolPtr(true),
		},
		{
			ID:              "disabled-check",
			Name:            "Disabled Check",
			Type:            "scheduler-test",
			Target:          "pass",
			IntervalSeconds: 1,
			Enabled:         boolPtr(false),
		},
	}

	store := newMockStore(checks)
	cfg := &Config{
		CheckIntervalSeconds: 60,
		Workers:              1,
	}
	runner := NewRunner(cfg, store)
	logger := log.New(log.Default().Writer(), "", log.Flags())

	scheduler := NewCheckScheduler(cfg, store, runner, logger)
	scheduler.Start()
	defer scheduler.Stop()

	// Wait a bit
	time.Sleep(2 * time.Second)

	// Verify only enabled check ran
	state := store.Snapshot()
	enabledCount := 0
	disabledCount := 0
	for _, result := range state.Results {
		if result.CheckID == "enabled-check" {
			enabledCount++
		}
		if result.CheckID == "disabled-check" {
			disabledCount++
		}
	}

	if enabledCount == 0 {
		t.Error("Enabled check should have run at least once")
	}
	if disabledCount > 0 {
		t.Errorf("Disabled check should not have run, but ran %d times", disabledCount)
	}
}

// Test concurrent access safety
func TestCheckScheduler_ConcurrentAccess(t *testing.T) {
	checks := []CheckConfig{
		{
			ID:              "concurrent-check",
			Name:            "Concurrent Check",
			Type:            "scheduler-test",
			Target:          "pass",
			IntervalSeconds: 1,
			Enabled:         boolPtr(true),
		},
	}

	store := newMockStore(checks)
	cfg := &Config{
		CheckIntervalSeconds: 60,
		Workers:              1,
	}
	runner := NewRunner(cfg, store)
	logger := log.New(log.Default().Writer(), "", log.Flags())

	scheduler := NewCheckScheduler(cfg, store, runner, logger)
	scheduler.Start()
	defer scheduler.Stop()

	// Perform concurrent operations
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			scheduler.RescheduleAll()
		}()
	}

	// Update check concurrently
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			check := CheckConfig{
				ID:              "concurrent-check",
				Name:            "Updated Check",
				Type:            "scheduler-test",
				Target:          "pass",
				IntervalSeconds: 2 + i,
				Enabled:         boolPtr(true),
			}
			store.UpsertCheck(check)
		}(i)
	}

	wg.Wait()

	// Should not panic or deadlock
}
