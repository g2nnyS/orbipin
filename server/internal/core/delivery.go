package core

import (
	"context"
	"time"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/view"
)

type deliveryResult struct {
	Status string
	Error  string
	Bytes  int
}

func (s *Service) deliver(deviceID, surfaceID, kind, token string, payload []byte, opts apns.SendOptions) deliveryResult {
	res := deliveryResult{Bytes: len(payload)}
	if !s.APNs.Configured() {
		res.Status = "skipped"
		res.Error = "APNs not configured"
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.APNs.Send(ctx, token, payload, opts); err != nil {
			res.Status = "failed"
			res.Error = err.Error()
		} else {
			res.Status = "sent"
		}
	}
	if err := s.Store.InsertDelivery(deviceID, surfaceID, kind, token, res.Status, res.Error, res.Bytes); err != nil {
		// Delivery logging must never block the state transition.
		_ = err
	}
	level := "info"
	if res.Status == "failed" {
		level = "warn"
	}
	data := map[string]any{"kind": kind, "status": res.Status, "payloadBytes": res.Bytes}
	if res.Error != "" {
		data["error"] = res.Error
	}
	var did, sid *string
	if deviceID != "" {
		did = &deviceID
	}
	if surfaceID != "" {
		sid = &surfaceID
	}
	s.recordEvent(model.Event{
		Type: "delivery", Level: level, DeviceID: did, SurfaceID: sid,
		Message: kind + " " + res.Status, Data: mustJSON(data),
	})
	return res
}

func liveState(sf *model.Surface) apns.LiveActivityContentState {
	viewRaw := sf.View
	if filtered, err := view.LiveActivityView(sf.View); err == nil {
		viewRaw = filtered
	}
	return apns.LiveActivityContentState{
		SurfaceID: sf.ID,
		Version:   sf.Version,
		Title:     sf.Title,
		View:      viewRaw,
		UpdatedAt: sf.UpdatedAt,
	}
}

func liveAttrs(sf *model.Surface) apns.LiveActivityAttributes {
	return apns.LiveActivityAttributes{SurfaceID: sf.ID}
}

func (s *Service) NotifySurfaceUpdated(sf *model.Surface) {
	devices, err := s.Store.ListDevices()
	if err != nil {
		return
	}
	wantWidget := containsString(sf.Presentations, "widget")
	wantLive := containsString(sf.Presentations, "live_activity")
	if !wantWidget && !wantLive {
		return
	}
	var liveRecords []model.LiveActivityRecord
	if wantLive {
		liveRecords, _ = s.Store.ActiveLiveActivitiesForSurface(sf.ID)
	}
	byDevice := map[string][]model.LiveActivityRecord{}
	for _, rec := range liveRecords {
		byDevice[rec.DeviceID] = append(byDevice[rec.DeviceID], rec)
	}
	for i := range devices {
		d := devices[i]
		if d.RevokedAt != nil {
			continue
		}
		_, widgetTok, startTok, err := s.Store.DevicePushTokens(d.ID)
		if err != nil {
			continue
		}
		if wantWidget && widgetTok != "" {
			s.deliver(d.ID, sf.ID, "widget_push", widgetTok, apns.WidgetPayload(), apns.SendOptions{
				PushType: "widgets", Topic: s.APNs.WidgetTopic(),
			})
		}
		if !wantLive {
			continue
		}
		if recs, ok := byDevice[d.ID]; ok && len(recs) > 0 {
			payload, perr := apns.LiveActivityPayload("update", liveAttrs(sf), liveState(sf), false, "")
			if perr == nil {
				for _, rec := range recs {
					if rec.PushToken == "" {
						continue
					}
					s.deliver(d.ID, sf.ID, "liveactivity_update", rec.PushToken, payload, apns.SendOptions{
						PushType: "liveactivity", Topic: s.APNs.LiveActivityTopic(), Priority: "10",
					})
				}
			}
			continue
		}
		// No activity registered yet: push-to-start only for offline devices with a token.
		if startTok == "" || s.IsDeviceOnline(d.ID) {
			continue
		}
		started, _ := s.Store.HasSentDelivery(d.ID, sf.ID, "liveactivity_start")
		if started {
			continue
		}
		payload, perr := apns.LiveActivityPayload("start", liveAttrs(sf), liveState(sf), true, sf.Title)
		if perr != nil {
			continue
		}
		s.deliver(d.ID, sf.ID, "liveactivity_start", startTok, payload, apns.SendOptions{
			PushType: "liveactivity", Topic: s.APNs.LiveActivityTopic(), Priority: "10",
		})
	}
}

func (s *Service) NotifySurfaceEnded(sf *model.Surface) {
	devices, err := s.Store.ListDevices()
	if err != nil {
		return
	}
	wantWidget := containsString(sf.Presentations, "widget")
	records, _ := s.Store.ActiveLiveActivitiesForSurface(sf.ID)
	byDevice := map[string][]model.LiveActivityRecord{}
	for _, rec := range records {
		byDevice[rec.DeviceID] = append(byDevice[rec.DeviceID], rec)
	}
	for i := range devices {
		d := devices[i]
		if d.RevokedAt != nil {
			continue
		}
		_, widgetTok, _, err := s.Store.DevicePushTokens(d.ID)
		if err != nil {
			continue
		}
		if wantWidget && widgetTok != "" {
			s.deliver(d.ID, sf.ID, "widget_push", widgetTok, apns.WidgetPayload(), apns.SendOptions{
				PushType: "widgets", Topic: s.APNs.WidgetTopic(),
			})
		}
		for _, rec := range byDevice[d.ID] {
			if rec.PushToken == "" {
				continue
			}
			payload, perr := apns.LiveActivityPayload("end", liveAttrs(sf), liveState(sf), false, "")
			if perr != nil {
				continue
			}
			s.deliver(d.ID, sf.ID, "liveactivity_end", rec.PushToken, payload, apns.SendOptions{
				PushType: "liveactivity", Topic: s.APNs.LiveActivityTopic(), Priority: "10",
			})
		}
	}
	if s.APNs.Configured() {
		_ = s.Store.MarkLiveActivitiesEnded(sf.ID)
	}
}
