package flow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

const migrateFlowSQL = `
CREATE TABLE IF NOT EXISTS bot_flow_state (
    user_id    BIGINT       NOT NULL,
    flow_name  TEXT         NOT NULL,
    step_name  TEXT         NOT NULL,
    data       TEXT         NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ  NOT NULL,
    PRIMARY KEY (user_id)
);`

// FlowState represents the persisted state for a user's active flow.
type FlowState struct {
	UserID    int64
	FlowName  string
	StepName  string
	Data      map[string]string
	ExpiresAt time.Time
}

// StateStore manages flow state in Postgres.
type StateStore struct {
	db *sql.DB
}

// NewStateStore migrates the schema and returns a StateStore.
func NewStateStore(ctx context.Context, db *sql.DB) (*StateStore, error) {
	if _, err := db.ExecContext(ctx, migrateFlowSQL); err != nil {
		return nil, fmt.Errorf("flow: migrate: %w", err)
	}
	return &StateStore{db: db}, nil
}

// Get retrieves the active flow state for userID. Returns nil if none or expired.
func (s *StateStore) Get(ctx context.Context, userID int64) (*FlowState, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT flow_name, step_name, data, expires_at
		 FROM bot_flow_state WHERE user_id = $1 AND expires_at > NOW()`,
		userID)

	var fs FlowState
	var rawData string
	if err := row.Scan(&fs.FlowName, &fs.StepName, &rawData, &fs.ExpiresAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("flow: get state: %w", err)
	}
	fs.UserID = userID
	if err := json.Unmarshal([]byte(rawData), &fs.Data); err != nil {
		fs.Data = make(map[string]string)
	}
	return &fs, nil
}

// Set persists flow state with the given TTL.
func (s *StateStore) Set(ctx context.Context, fs *FlowState, ttl time.Duration) error {
	raw, err := json.Marshal(fs.Data)
	if err != nil {
		return fmt.Errorf("flow: marshal state: %w", err)
	}
	expires := time.Now().Add(ttl)

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO bot_flow_state (user_id, flow_name, step_name, data, expires_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id) DO UPDATE
		 SET flow_name = EXCLUDED.flow_name,
		     step_name = EXCLUDED.step_name,
		     data      = EXCLUDED.data,
		     expires_at = EXCLUDED.expires_at`,
		fs.UserID, fs.FlowName, fs.StepName, string(raw), expires)
	if err != nil {
		return fmt.Errorf("flow: set state: %w", err)
	}
	return nil
}

// Del removes any active flow state for userID.
func (s *StateStore) Del(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM bot_flow_state WHERE user_id = $1`, userID)
	if err != nil {
		return fmt.Errorf("flow: delete state: %w", err)
	}
	return nil
}
