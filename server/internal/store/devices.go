package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/orbipin/orbipin/server/internal/model"
)

var (
	ErrPairingCodeInvalid = errors.New("pairing code is invalid or expired")
	ErrDeviceNotFound     = errors.New("device not found")
)

func (s *Store) CreatePairingCode() (string, int64, error) {
	for attempt := 0; attempt < 5; attempt++ {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", 0, err
		}
		var sb strings.Builder
		for _, c := range b {
			sb.WriteByte('0' + c%10)
		}
		code := sb.String()
		now := model.NowMs()
		exp := now + 10*60*1000
		_, err := s.db.Exec(`INSERT INTO pairing_codes(code, expires_at, created_at) VALUES(?, ?, ?)`, code, exp, now)
		if err == nil {
			return code, exp, nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "unique") {
			return "", 0, err
		}
	}
	return "", 0, fmt.Errorf("could not allocate pairing code")
}

func (s *Store) PairDevice(code, name, platform, devModel, osVersion string, caps model.DeviceCapabilities) (model.Device, string, error) {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return model.Device{}, "", err
	}
	defer tx.Rollback()

	var expiresAt int64
	var usedAt sql.NullInt64
	err = tx.QueryRow(`SELECT expires_at, used_at FROM pairing_codes WHERE code = ?`, strings.TrimSpace(code)).Scan(&expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Device{}, "", ErrPairingCodeInvalid
	}
	if err != nil {
		return model.Device{}, "", err
	}
	if usedAt.Valid || expiresAt <= now {
		return model.Device{}, "", ErrPairingCodeInvalid
	}
	if _, err := tx.Exec(`UPDATE pairing_codes SET used_at = ? WHERE code = ?`, now, code); err != nil {
		return model.Device{}, "", err
	}
	if name == "" {
		name = "Device"
	}
	if platform == "" {
		platform = "ios"
	}
	capsJSON, _ := json.Marshal(caps)
	deviceID := NewID("dev")
	if _, err := tx.Exec(`INSERT INTO devices(id, name, platform, model, os_version, capabilities, created_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		deviceID, name, platform, devModel, osVersion, string(capsJSON), now); err != nil {
		return model.Device{}, "", err
	}
	raw, hash := GenerateToken("device")
	tokenID := NewID("tok")
	if _, err := tx.Exec(`INSERT INTO tokens(id, name, kind, token_hash, device_id, created_at) VALUES(?, ?, 'device', ?, ?, ?)`,
		tokenID, name, hash, deviceID, now); err != nil {
		return model.Device{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return model.Device{}, "", err
	}
	d, err := s.GetDevice(deviceID)
	if err != nil {
		return model.Device{}, "", err
	}
	return *d, raw, nil
}

func (s *Store) ListDevices() ([]model.Device, error) {
	rows, err := s.db.Query(`SELECT id, name, platform, model, os_version, capabilities, app_push_token, widget_push_token, live_activity_start_token, push_updated_at, created_at, last_seen_at, revoked_at FROM devices ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Device{}
	now := model.NowMs()
	for rows.Next() {
		d, err := scanDevice(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDevice(row rowScanner, now int64) (*model.Device, error) {
	var d model.Device
	var caps, appTok, widgetTok, startTok string
	var pushUpdated, lastSeen, created, revoked sql.NullInt64
	if err := row.Scan(&d.ID, &d.Name, &d.Platform, &d.Model, &d.OSVersion, &caps, &appTok, &widgetTok, &startTok, &pushUpdated, &created, &lastSeen, &revoked); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(caps), &d.Capabilities)
	d.CreatedAt = model.FormatMs(created.Int64)
	d.LastSeenAt = model.FormatMsPtr(nullInt(lastSeen))
	d.RevokedAt = model.FormatMsPtr(nullInt(revoked))
	d.Online = lastSeen.Valid && now-lastSeen.Int64 < 90_000 && !revoked.Valid
	d.Push = model.DevicePush{
		App:               appTok != "",
		Widget:            widgetTok != "",
		LiveActivityStart: startTok != "",
		UpdatedAt:         model.FormatMsPtr(nullInt(pushUpdated)),
	}
	return &d, nil
}

func (s *Store) GetDevice(id string) (*model.Device, error) {
	row := s.db.QueryRow(`SELECT id, name, platform, model, os_version, capabilities, app_push_token, widget_push_token, live_activity_start_token, push_updated_at, created_at, last_seen_at, revoked_at FROM devices WHERE id = ?`, id)
	d, err := scanDevice(row, model.NowMs())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDeviceNotFound
	}
	return d, err
}

func (s *Store) RenameDevice(id, name string) error {
	res, err := s.db.Exec(`UPDATE devices SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

func (s *Store) RevokeDevice(id string) error {
	now := model.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE devices SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDeviceNotFound
	}
	if _, err := tx.Exec(`UPDATE tokens SET revoked_at = ? WHERE device_id = ? AND revoked_at IS NULL`, now, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE live_activities SET ended_at = ? WHERE device_id = ? AND ended_at IS NULL`, now, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) TouchDevice(id string) error {
	_, err := s.db.Exec(`UPDATE devices SET last_seen_at = ? WHERE id = ?`, model.NowMs(), id)
	return err
}

func (s *Store) UpdateDevicePushToken(deviceID, kind, token string) error {
	var col string
	switch kind {
	case "app":
		col = "app_push_token"
	case "widget":
		col = "widget_push_token"
	case "live_activity_start":
		col = "live_activity_start_token"
	default:
		return fmt.Errorf("unsupported push token kind %q", kind)
	}
	res, err := s.db.Exec(`UPDATE devices SET `+col+` = ?, push_updated_at = ? WHERE id = ?`, token, model.NowMs(), deviceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

// DevicePushTokens returns raw tokens for APNs delivery (internal use only).
func (s *Store) DevicePushTokens(deviceID string) (app, widget, liveStart string, err error) {
	err = s.db.QueryRow(`SELECT app_push_token, widget_push_token, live_activity_start_token FROM devices WHERE id = ?`, deviceID).Scan(&app, &widget, &liveStart)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", ErrDeviceNotFound
	}
	return
}

func (s *Store) UpsertLiveActivity(deviceID, surfaceID, activityID, pushToken string) error {
	now := model.NowMs()
	if activityID != "" {
		var id string
		err := s.db.QueryRow(`SELECT id FROM live_activities WHERE device_id = ? AND activity_id = ?`, deviceID, activityID).Scan(&id)
		if err == nil {
			_, err = s.db.Exec(`UPDATE live_activities SET push_token = ?, updated_at = ?, ended_at = NULL WHERE id = ?`, pushToken, now, id)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	_, err := s.db.Exec(`INSERT INTO live_activities(id, device_id, surface_id, activity_id, push_token, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		NewID("lva"), deviceID, surfaceID, activityID, pushToken, now, now)
	return err
}

func (s *Store) EndLiveActivity(deviceID, activityID string) error {
	_, err := s.db.Exec(`UPDATE live_activities SET ended_at = ? WHERE device_id = ? AND activity_id = ? AND ended_at IS NULL`, model.NowMs(), deviceID, activityID)
	return err
}

func (s *Store) ActiveLiveActivitiesForSurface(surfaceID string) ([]model.LiveActivityRecord, error) {
	rows, err := s.db.Query(`SELECT id, device_id, surface_id, activity_id, push_token FROM live_activities WHERE surface_id = ? AND ended_at IS NULL`, surfaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.LiveActivityRecord{}
	for rows.Next() {
		var r model.LiveActivityRecord
		if err := rows.Scan(&r.ID, &r.DeviceID, &r.SurfaceID, &r.ActivityID, &r.PushToken); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) MarkLiveActivitiesEnded(surfaceID string) error {
	_, err := s.db.Exec(`UPDATE live_activities SET ended_at = ? WHERE surface_id = ? AND ended_at IS NULL`, model.NowMs(), surfaceID)
	return err
}
