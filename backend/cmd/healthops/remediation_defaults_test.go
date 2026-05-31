package main

import (
	"errors"
	"log"
	"testing"
	"time"

	"health-ops/backend/internal/monitoring/remediation"
)

func TestSeedDemoRemediationActionsIfEmptyDoesNotSeedProduction(t *testing.T) {
	repo := &fakeRemediationRepo{}

	seedDemoRemediationActionsIfEmpty(repo, false, log.New(testingWriter{t}, "", 0))

	if len(repo.createdActions) != 0 {
		t.Fatalf("production seeded %d remediation actions, want 0", len(repo.createdActions))
	}
	if repo.savedConfig != nil {
		t.Fatalf("production saved remediation config: %+v", *repo.savedConfig)
	}
}

func TestSeedDemoRemediationActionsIfEmptySeedsDemo(t *testing.T) {
	repo := &fakeRemediationRepo{}

	seedDemoRemediationActionsIfEmpty(repo, true, log.New(testingWriter{t}, "", 0))

	if got := len(repo.createdActions); got != 4 {
		t.Fatalf("seeded actions = %d, want 4", got)
	}
	if repo.savedConfig == nil {
		t.Fatal("demo did not save remediation config")
	}
	if !repo.savedConfig.Enabled {
		t.Fatal("demo remediation config should be enabled")
	}
	if repo.savedConfig.DryRun {
		t.Fatal("demo remediation config should execute actions, not dry-run")
	}
}

func TestSeedDemoRemediationActionsIfEmptyKeepsExistingRegistry(t *testing.T) {
	repo := &fakeRemediationRepo{
		actions: []remediation.AllowedAction{{ID: "existing", Name: "Existing"}},
	}

	seedDemoRemediationActionsIfEmpty(repo, true, log.New(testingWriter{t}, "", 0))

	if len(repo.createdActions) != 0 {
		t.Fatalf("created actions despite existing registry: %+v", repo.createdActions)
	}
	if repo.savedConfig != nil {
		t.Fatalf("overwrote config despite existing registry: %+v", *repo.savedConfig)
	}
}

type testingWriter struct {
	t *testing.T
}

func (w testingWriter) Write(p []byte) (int, error) {
	w.t.Log(string(p))
	return len(p), nil
}

type fakeRemediationRepo struct {
	actions        []remediation.AllowedAction
	createdActions []remediation.AllowedAction
	savedConfig    *remediation.GlobalConfig
}

func (r *fakeRemediationRepo) GetConfig() (remediation.GlobalConfig, error) {
	if r.savedConfig != nil {
		return *r.savedConfig, nil
	}
	return remediation.DefaultGlobalConfig(), nil
}

func (r *fakeRemediationRepo) SaveConfig(cfg remediation.GlobalConfig) error {
	r.savedConfig = &cfg
	return nil
}

func (r *fakeRemediationRepo) ListActions() ([]remediation.AllowedAction, error) {
	return append([]remediation.AllowedAction(nil), r.actions...), nil
}

func (r *fakeRemediationRepo) GetAction(id string) (remediation.AllowedAction, error) {
	for _, action := range r.actions {
		if action.ID == id {
			return action, nil
		}
	}
	return remediation.AllowedAction{}, errors.New("not found")
}

func (r *fakeRemediationRepo) CreateAction(action remediation.AllowedAction) error {
	r.createdActions = append(r.createdActions, action)
	r.actions = append(r.actions, action)
	return nil
}

func (r *fakeRemediationRepo) UpdateAction(action remediation.AllowedAction) error {
	for i := range r.actions {
		if r.actions[i].ID == action.ID {
			r.actions[i] = action
			return nil
		}
	}
	return errors.New("not found")
}

func (r *fakeRemediationRepo) DeleteAction(id string) error {
	for i := range r.actions {
		if r.actions[i].ID == id {
			r.actions = append(r.actions[:i], r.actions[i+1:]...)
			return nil
		}
	}
	return errors.New("not found")
}

func (r *fakeRemediationRepo) ListAttempts(remediation.AttemptFilter) ([]remediation.Attempt, error) {
	return nil, nil
}

func (r *fakeRemediationRepo) GetAttempt(string) (remediation.Attempt, error) {
	return remediation.Attempt{}, errors.New("not found")
}

func (r *fakeRemediationRepo) CreateAttempt(remediation.Attempt) error {
	return nil
}

func (r *fakeRemediationRepo) UpdateAttempt(string, func(*remediation.Attempt)) error {
	return nil
}

func (r *fakeRemediationRepo) CountAttempts(string, string) (int, error) {
	return 0, nil
}

func (r *fakeRemediationRepo) LastAttempt(string) (*remediation.Attempt, error) {
	return nil, nil
}

func (r *fakeRemediationRepo) PruneBefore(time.Time) error {
	return nil
}
