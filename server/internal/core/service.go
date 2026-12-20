package core

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/orbipin/orbipin/server/internal/apns"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/runtime"
	"github.com/orbipin/orbipin/server/internal/store"
)

type Service struct {
	Store      *store.Store
	Bus        *bus.Bus
	APNs       *apns.Client
	Runtime    *runtime.Engine
	PublicURL  string
	Clock      func() int64
	HTTPClient *http.Client

	onlineMu sync.RWMutex
	online   map[string]int
	delivery *dispatcher
}

func New(st *store.Store, b *bus.Bus, apnsClient *apns.Client, rt *runtime.Engine, publicURL string) *Service {
	s := &Service{
		Store:     st,
		Bus:       b,
		APNs:      apnsClient,
		Runtime:   rt,
		PublicURL: strings.TrimRight(publicURL, "/"),
		online:    map[string]int{},
	}
	s.delivery = &dispatcher{db: st, push: apnsClient, online: s.IsDeviceOnline, record: s.recordEvent, signal: make(chan struct{}, 1)}
	return s
}

func (s *Service) now() int64 {
	if s.Clock != nil {
		return s.Clock()
	}
	return model.NowMs()
}

func (s *Service) recordEvent(e model.Event) model.Event {
	if e.ID == "" {
		e.ID = store.NewID("evt")
	}
	if err := s.Store.InsertEvent(&e); err != nil {
		log.Printf("record event: %v", err)
	}
	s.Bus.Publish(map[string]any{"type": "event", "event": e})
	return e
}

func (s *Service) broadcastSurface(sf *model.Surface, ended bool) {
	typ := "surface.updated"
	if ended {
		typ = "surface.ended"
	}
	s.Bus.Publish(map[string]any{"type": typ, "surface": sf})
}

func (s *Service) broadcastProgram(p *model.ProgramDetail) {
	s.cardsChanged()
	s.Bus.Publish(map[string]any{"type": "program.updated", "program": map[string]any{"id": p.ID, "latestVersion": p.LatestVersion}})
}

func (s *Service) broadcastDevice(d *model.Device) {
	s.Bus.Publish(map[string]any{"type": "device.updated", "device": d})
}

// RecordDeviceEvent records an event attributed to a device.
func (s *Service) RecordDeviceEvent(eventType, deviceID string, data map[string]any) {
	id := deviceID
	s.recordEvent(model.Event{
		Type: eventType, Level: "info", DeviceID: &id, Message: eventType, Data: mustJSON(data),
	})
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}
