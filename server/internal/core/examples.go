package core

import (
	"errors"

	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/samples"
	"github.com/orbipin/orbipin/server/internal/store"
)

func (s *Service) InstallExample(id, language string) (store.ExampleInstallation, error) {
	if language != "en" && language != "zh" {
		return store.ExampleInstallation{}, apperr.BadRequest("invalid_language", "language must be en or zh")
	}
	input, ok := samples.Lookup(id, language)
	if !ok {
		return store.ExampleInstallation{}, apperr.NotFound("example_not_found", "unknown example")
	}
	data, err := s.prepareProgram(input)
	if err != nil {
		return store.ExampleInstallation{}, err
	}
	// Language changes never modify a user's existing example.
	other := "en"
	if language == "en" {
		other = "zh"
	}
	alternateSource := data.Source
	if alternate, ok := samples.Lookup(id, other); ok {
		alternateSource = *alternate.Source
	}
	result, err := s.Store.InstallExample(data, alternateSource, s.now())
	switch {
	case errors.Is(err, store.ErrSurfaceLimit):
		err = apperr.New(409, "surface_limit", store.ErrSurfaceLimit.Error())
	case errors.Is(err, store.ErrProgramDisabled):
		err = apperr.Conflict("program_disabled", "program is disabled")
	case errors.Is(err, store.ErrCardRemoved):
		err = apperr.Conflict("card_removed", "restore this card from Removed Cards")
	case errors.Is(err, store.ErrCardPaused):
		err = apperr.Conflict("card_paused", "resume this card from the library")
	case err != nil:
		err = queueError(programError(err))
	case result.Created:
		s.broadcastProgram(result.ProgramID, 1)
	}
	return result, err
}
