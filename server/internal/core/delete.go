package core

import (
	"errors"
	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

func (s *Service) DeleteProgram(id string) error {
	ended, err := s.Store.DeleteProgram(id)
	if errors.Is(err, store.ErrProgramNotFound) {
		return apperr.NotFound("program_not_found", "program not found")
	}
	if err != nil {
		return err
	}
	for i := range ended {
		sf := ended[i]
		pid := id
		s.recordEvent(model.Event{
			Type: "surface.ended", Level: "info", ProgramID: &pid, SurfaceID: &sf.ID,
			Message: sf.Title, Data: mustJSON(map[string]any{"version": sf.Version, "reason": "program_deleted"}),
		})
		if current, err := s.Store.PresentedSurface(sf.ID); err == nil && !current.Removed {
			s.broadcastSurface(current, true)
		}
	}
	s.cardsChanged()
	s.Bus.Publish(map[string]any{"type": "program.deleted", "programId": id})
	return nil
}
