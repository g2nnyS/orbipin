package store

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

func openSetupDB(t *testing.T, path string) *Store {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func useSetup(t *testing.T, s *Store, code string, now int64, commit bool) (bool, error) {
	t.Helper()
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	recovery, err := consumeSetup(tx, code, now)
	if err == nil && commit {
		err = tx.Commit()
	}
	return recovery, err
}

func TestSetupCodeIsHashedExpiringAndSingleUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.db")
	server := openSetupDB(t, path)
	operator := openSetupDB(t, path)
	before := model.NowMs()
	code, expires, err := operator.IssueSetupCode(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := strings.CutPrefix(code, SetupCodePrefix)
	random, err := base64.RawURLEncoding.DecodeString(raw)
	if !ok || err != nil || len(random) != 32 {
		t.Fatal("unexpected setup code format")
	}
	ttl := (10 * time.Minute).Milliseconds()
	if expires < before+ttl || expires > model.NowMs()+ttl {
		t.Fatal("setup link did not get a ten-minute lifetime")
	}
	var hash string
	if err := server.db.QueryRow("SELECT code_hash FROM setup_codes").Scan(&hash); err != nil || hash != HashToken(code) {
		t.Fatalf("incorrect stored digest: %v", err)
	}
	if _, err := useSetup(t, server, code, expires, true); !errors.Is(err, ErrPairingCodeInvalid) {
		t.Fatalf("accepted expired code: %v", err)
	}
	if _, err := useSetup(t, server, code+"!", before, true); !errors.Is(err, ErrPairingCodeInvalid) {
		t.Fatalf("accepted invalid code: %v", err)
	}
	if recovery, err := useSetup(t, server, code, expires-1, false); err != nil || recovery {
		t.Fatalf("before rollback: %v %v", recovery, err)
	}
	if recovery, err := useSetup(t, server, code, expires-1, true); err != nil || recovery {
		t.Fatalf("retry after rollback: %v %v", recovery, err)
	}
	if _, err := useSetup(t, operator, code, expires-1, true); !errors.Is(err, ErrPairingCodeInvalid) {
		t.Fatalf("accepted reused code: %v", err)
	}
}

func TestSetupRotationAndRecoveryAfterDeviceLoss(t *testing.T) {
	s := openSetupDB(t, filepath.Join(t.TempDir(), "setup.db"))
	if _, _, err := s.EnsureAdminToken("explicit-test-admin"); err != nil {
		t.Fatal(err)
	}
	// A legacy admin token must not prevent migration to an admin device.
	first, _, err := s.IssueSetupCode(false)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.IssueSetupCode(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := useSetup(t, s, first, model.NowMs(), true); !errors.Is(err, ErrPairingCodeInvalid) {
		t.Fatalf("old link survived rotation: %v", err)
	}
	if _, err := s.db.Exec("INSERT INTO settings(key,value) VALUES ('management_initialized','1')"); err != nil {
		t.Fatal(err)
	}
	if _, err := useSetup(t, s, second, model.NowMs(), true); !errors.Is(err, ErrPairingCodeInvalid) {
		t.Fatalf("init accepted after management setup: %v", err)
	}
	code, _, err := s.IssueSetupCode(true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.IssueSetupCode(false); !errors.Is(err, ErrSetupInitialized) {
		t.Fatalf("init accepted without recovery: %v", err)
	}
	if state, err := s.SetupState(); err != nil || !state.Initialized || !state.LegacyAdmin || !state.Pending {
		t.Fatalf("setup state: %+v %v", state, err)
	}
	if recovery, err := useSetup(t, s, code, model.NowMs(), true); err != nil || !recovery {
		t.Fatalf("failed init displaced the recovery link: %v %v", recovery, err)
	}
	if state, err := s.SetupState(); err != nil || state.Pending {
		t.Fatalf("pending setup after consumption: %+v %v", state, err)
	}
}
