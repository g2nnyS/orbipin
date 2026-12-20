package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

const SetupCodePrefix = "op_setup_"

const managementInitialized = `EXISTS(SELECT 1 FROM settings WHERE key='management_initialized')`

var ErrSetupInitialized = errors.New("management is already initialized. Use orbipin recover to replace lost administrator devices")

// Startup must respect an existing deployment and any setup link already issued
// by an operator, including one created before the server was started.
type SetupState struct {
	Initialized bool
	LegacyAdmin bool
	Pending     bool
}

func (s *Store) SetupState() (SetupState, error) {
	var state SetupState
	err := s.db.QueryRow(`SELECT `+managementInitialized+`,
        EXISTS(SELECT 1 FROM settings WHERE key='admin_token_hash'),
        EXISTS(SELECT 1 FROM setup_codes WHERE expires_at>?)`, model.NowMs()).
		Scan(&state.Initialized, &state.LegacyAdmin, &state.Pending)
	return state, err
}

// IssueSetupCode invalidates any earlier link in the same transaction. Taking
// the SQLite writer lock before the eligibility check serializes this command
// with pairing in the running server. A rejected init keeps a recovery link valid.
func (s *Store) IssueSetupCode(recovery bool) (string, int64, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", 0, err
	}
	code := SetupCodePrefix + base64.RawURLEncoding.EncodeToString(random[:])

	tx, err := s.db.Begin()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM setup_codes"); err != nil {
		return "", 0, err
	}
	expiresAt := model.NowMs() + (10 * time.Minute).Milliseconds()
	result, err := tx.Exec(`INSERT INTO setup_codes(code_hash,expires_at,recovery)
        SELECT ?,?,? WHERE ? OR NOT `+managementInitialized,
		HashToken(code), expiresAt, recovery, recovery)
	if err != nil {
		return "", 0, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return "", 0, err
	} else if n == 0 {
		return "", 0, ErrSetupInitialized
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	return code, expiresAt, nil
}

// The caller commits consumption together with the new administrator device.
// A failed pairing rolls back the deletion, keeping the link usable.
func consumeSetup(tx *transaction, code string, now int64) (bool, error) {
	var recovery bool
	err := tx.QueryRow(`DELETE FROM setup_codes WHERE code_hash=? AND expires_at>?
        AND (recovery=1 OR NOT `+managementInitialized+`)
        RETURNING recovery`, HashToken(code), now).Scan(&recovery)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrPairingCodeInvalid
	}
	return recovery, err
}
