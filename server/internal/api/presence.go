package api

import (
	"sync"

	"github.com/gorilla/websocket"
	"github.com/orbipin/orbipin/server/internal/bus"
	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/store"
)

type wsRoom struct {
	bus      *bus.Bus
	sessions map[*websocket.Conn]*authInfo
	online   map[string]int
}

// presenceHub tracks live WebSockets and online device counts only for
// workspaces with active connections. Idle workspaces hold zero memory.
type presenceHub struct {
	mu    sync.RWMutex
	rooms map[string]*wsRoom
}

func newPresenceHub() *presenceHub {
	return &presenceHub{rooms: make(map[string]*wsRoom)}
}

func (h *presenceHub) ensureRoomLocked(ws string) *wsRoom {
	room := h.rooms[ws]
	if room == nil {
		room = &wsRoom{
			bus:      bus.New(),
			sessions: make(map[*websocket.Conn]*authInfo),
			online:   make(map[string]int),
		}
		h.rooms[ws] = room
	}
	return room
}

func (h *presenceHub) cleanupRoomLocked(ws string, room *wsRoom) {
	if len(room.sessions) == 0 && len(room.online) == 0 {
		delete(h.rooms, ws)
	}
}

func (h *presenceHub) RoomCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms)
}

func (h *presenceHub) Publish(ws string, msg map[string]any) {
	h.mu.RLock()
	room := h.rooms[ws]
	var b *bus.Bus
	if room != nil {
		b = room.bus
	}
	h.mu.RUnlock()
	if b != nil {
		b.Publish(msg)
	}
}

func (h *presenceHub) Subscribe(ws string) (<-chan map[string]any, func()) {
	h.mu.Lock()
	room := h.ensureRoomLocked(ws)
	b := room.bus
	h.mu.Unlock()
	return b.Subscribe()
}

func (h *presenceHub) AddSocket(ws string, c *websocket.Conn, a *authInfo) {
	h.mu.Lock()
	room := h.ensureRoomLocked(ws)
	room.sessions[c] = a
	h.mu.Unlock()
}

func (h *presenceHub) RemoveSocket(ws string, c *websocket.Conn) {
	h.mu.Lock()
	if room := h.rooms[ws]; room != nil {
		delete(room.sessions, c)
		h.cleanupRoomLocked(ws, room)
	}
	h.mu.Unlock()
}

func (h *presenceHub) DeviceConnected(ws, deviceID string) {
	h.mu.Lock()
	room := h.ensureRoomLocked(ws)
	room.online[deviceID]++
	h.mu.Unlock()
}

func (h *presenceHub) DeviceDisconnected(ws, deviceID string) {
	h.mu.Lock()
	if room := h.rooms[ws]; room != nil {
		if room.online[deviceID] <= 1 {
			delete(room.online, deviceID)
		} else {
			room.online[deviceID]--
		}
		h.cleanupRoomLocked(ws, room)
	}
	h.mu.Unlock()
}

func (h *presenceHub) IsDeviceOnline(ws, deviceID string) bool {
	h.mu.RLock()
	room := h.rooms[ws]
	online := room != nil && room.online[deviceID] > 0
	h.mu.RUnlock()
	return online
}

func (h *presenceHub) Revoke(ws, kind, id string) {
	h.mu.Lock()
	room := h.rooms[ws]
	var closeList []*websocket.Conn
	if room != nil {
		for c, a := range room.sessions {
			if (kind == "device" && a.DeviceID != nil && *a.DeviceID == id) || (kind == "token" && id == a.TokenID) {
				closeList = append(closeList, c)
				delete(room.sessions, c)
			}
		}
		h.cleanupRoomLocked(ws, room)
	}
	h.mu.Unlock()
	for _, c := range closeList {
		_ = c.Close()
	}
}

func (h *presenceHub) Revalidate(ws string, db *store.Store) {
	h.mu.RLock()
	hasRoom := h.rooms[ws] != nil
	h.mu.RUnlock()
	if !hasRoom {
		return
	}
	active, _ := db.ActiveTokenIDs()
	h.mu.Lock()
	room := h.rooms[ws]
	var closeList []*websocket.Conn
	if room != nil {
		for c, a := range room.sessions {
			if !active[a.TokenID] {
				delete(room.sessions, c)
				closeList = append(closeList, c)
			}
		}
		h.cleanupRoomLocked(ws, room)
	}
	h.mu.Unlock()
	for _, c := range closeList {
		_ = c.Close()
	}
}

func (h *presenceHub) CloseWorkspace(ws string) {
	h.mu.Lock()
	room := h.rooms[ws]
	delete(h.rooms, ws)
	var closeList []*websocket.Conn
	if room != nil {
		for c := range room.sessions {
			closeList = append(closeList, c)
		}
	}
	h.mu.Unlock()
	for _, c := range closeList {
		_ = c.Close()
	}
}

func (h *presenceHub) For(ws string) core.Presence {
	return workspacePresence{hub: h, ws: ws}
}

type workspacePresence struct {
	hub *presenceHub
	ws  string
}

func (p workspacePresence) Publish(msg map[string]any)       { p.hub.Publish(p.ws, msg) }
func (p workspacePresence) DeviceConnected(deviceID string)  { p.hub.DeviceConnected(p.ws, deviceID) }
func (p workspacePresence) DeviceDisconnected(id string)     { p.hub.DeviceDisconnected(p.ws, id) }
func (p workspacePresence) IsDeviceOnline(id string) bool    { return p.hub.IsDeviceOnline(p.ws, id) }
