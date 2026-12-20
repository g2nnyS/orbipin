package core

import (
	"errors"
	"slices"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

// Preferences apply to every presentation of a card, independently of its JS producer.
func (s *Service) PatchCard(id string, patch model.CardPatch) error {
	if patch.Paused == nil && patch.Locations == nil && patch.Removed == nil {
		return apperr.BadRequest("invalid_patch", "expected paused, locations or removed")
	}
	if patch.Locations != nil {
		seen := map[string]bool{}
		for _, location := range *patch.Locations {
			if (location != "widget" && location != "live_activity" && location != "menu_bar") || seen[location] {
				return apperr.BadRequest("invalid_locations", "use widget, live_activity or menu_bar once each")
			}
			seen[location] = true
		}
	}
	err := s.Store.SetCardPreferences(id, patch)
	if errors.Is(err, store.ErrCardNotFound) {
		return apperr.NotFound("card_not_found", "card not found")
	}
	if err != nil {
		return err
	}
	s.cardsChanged()
	return nil
}

func (s *Service) cardsChanged() {
	s.Bus.Publish(map[string]any{"type": "cards.changed"})
	s.wakeDelivery()
}

func (s *Service) DeviceSurfaces() ([]model.Surface, error) {
	items, err := s.Store.ActiveSurfaces(s.now())
	if err != nil {
		return nil, err
	}
	if err = s.Store.Enrich(items); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(sf model.Surface) bool { return sf.Removed }), nil
}

func (s *Service) interactiveSurface(id string) (*model.Surface, error) {
	sf, err := s.Store.PresentedSurface(id)
	if errors.Is(err, store.ErrSurfaceNotFound) || (err == nil && sf.Removed) {
		return nil, apperr.NotFound("surface_not_found", "surface not found")
	}
	if err != nil {
		return nil, err
	}
	if sf.Status != "active" || sf.Paused {
		return nil, apperr.Conflict("surface_not_active", "surface is not active")
	}
	if sf.ExpiresAt != "" {
		if ms, err := model.ParseTime(sf.ExpiresAt); err != nil || ms <= s.now() {
			return nil, apperr.Conflict("surface_not_active", "surface has expired")
		}
	}
	return sf, nil
}

func (s *Service) RegisterActivity(deviceID, surfaceID, activityID, pushToken, origin string) error {
	if origin != "" && origin != "local" && origin != "observed" {
		return apperr.BadRequest("invalid_origin", "origin must be local or observed")
	}
	sf, err := s.interactiveSurface(surfaceID)
	if err != nil {
		return err
	}
	if !slices.Contains(sf.Presentations, "live_activity") || !slices.Contains(sf.Locations, "live_activity") {
		return apperr.Conflict("activity_disabled", "live activities are disabled for this card")
	}
	created, err := s.Store.UpsertLiveActivity(deviceID, sf, activityID, pushToken)
	if errors.Is(err, store.ErrSurfaceConflict) {
		return apperr.Conflict("activity_changed", "activity has already ended or changed")
	}
	if err != nil {
		return err
	}
	if created {
		// The client reports where it first noticed the activity. Observation
		// alone does not prove APNs displayed it at a particular time.
		data := map[string]any{"surfaceId": surfaceID}
		if origin != "" {
			data["origin"] = origin
		}
		s.RecordDeviceEvent("live_activity.started", deviceID, data)
	}
	s.wakeDelivery()
	return nil
}
