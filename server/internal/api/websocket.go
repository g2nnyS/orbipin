package api

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/orbipin/orbipin/server/internal/apperr"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

func (srv *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	raw := bearerFromHeader(r)
	legacyQuery := raw == ""
	if legacyQuery && !srv.svc.Store.Hosted() {
		raw = r.URL.Query().Get("token")
	}
	a, err := srv.resolveToken(raw)
	if err != nil {
		srv.writeErr(w, err)
		return
	}
	if a == nil || (legacyQuery && a.Role != "device") {
		srv.writeErr(w, apperr.New(401, "unauthorized", "missing or invalid token"))
		return
	}
	srv.serveWS(w, r, a, func() bool {
		current, err := srv.resolveToken(raw)
		return err == nil && current != nil
	})
}

func (srv *Server) serveWS(w http.ResponseWriter, r *http.Request, a *authInfo, recheck func() bool) {
	// Gorilla writes its own handshake after hijacking the connection.
	header := http.Header{requestIDHeader: w.Header().Values(requestIDHeader)}
	conn, err := srv.upgrader.Upgrade(w, r, header)
	if err != nil {
		return
	}
	defer conn.Close()
	if rec, ok := w.(*statusRecorder); ok {
		rec.status = http.StatusSwitchingProtocols
		rec.logRequest(r, rec.status)
	}
	srv.addSocket(conn, a)
	defer srv.removeSocket(conn)
	// A revoke may have committed between authentication and registration.
	if recheck != nil && !recheck() {
		return
	}
	conn.SetReadLimit(4096)
	const heartbeat = 25 * time.Second
	pong := func(string) error { return conn.SetReadDeadline(time.Now().Add(3 * heartbeat)) }
	_ = pong("")
	conn.SetPongHandler(pong)
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	if a.Role == "device" && a.DeviceID != nil {
		srv.svc.DeviceConnected(*a.DeviceID)
		defer srv.svc.DeviceDisconnected(*a.DeviceID)
	}
	ch, unsub := srv.subscribeBus()
	defer unsub()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
	if err := conn.WriteJSON(map[string]any{"type": "hello", "serverTime": model.FormatMs(model.NowMs())}); err != nil {
		return
	}
	for {
		select {
		case <-done:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return
			}
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if !a.mayReceive(msg) {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}
}

// The registry stores only identities. Never retain bearer credentials.
type socketRegistry struct {
	mu       sync.Mutex
	sessions map[*websocket.Conn]*authInfo
}

func (s *socketRegistry) add(c *websocket.Conn, a *authInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions == nil {
		s.sessions = make(map[*websocket.Conn]*authInfo)
	}
	s.sessions[c] = a
}

func (s *socketRegistry) remove(c *websocket.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, c)
}

func (s *socketRegistry) revoke(kind, id string) {
	s.mu.Lock()
	var closeList []*websocket.Conn
	for c, a := range s.sessions {
		if (kind == "device" && a.DeviceID != nil && *a.DeviceID == id) || (kind == "token" && id == a.TokenID) {
			closeList = append(closeList, c)
			delete(s.sessions, c)
		}
	}
	s.mu.Unlock()
	for _, c := range closeList {
		_ = c.Close()
	}
}

func (a *authInfo) mayReceive(msg map[string]any) bool {
	if a.Role == "admin" {
		return true
	}
	switch msg["type"] {
	case "surface.ended", "surface.updated", "cards.changed":
		return true
	case "device.updated":
		d, ok := msg["device"].(*model.Device)
		return ok && a.DeviceID != nil && *a.DeviceID == d.ID
	case "program.updated", "program.deleted", "event":
		return a.Role == "agent"
	}
	return false
}

func (s *socketRegistry) revalidate(db *store.Store) {
	s.mu.Lock()
	// A persistence error closes existing sockets. Reconnection authenticates again.
	active, _ := db.ActiveTokenIDs()
	var closeList []*websocket.Conn
	for c, a := range s.sessions {
		if !active[a.TokenID] {
			delete(s.sessions, c)
			closeList = append(closeList, c)
		}
	}
	s.mu.Unlock()
	for _, c := range closeList {
		_ = c.Close()
	}
}
