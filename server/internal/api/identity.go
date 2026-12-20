package api

import (
	"errors"
	"strings"

	"github.com/orbipin/orbipin/server/internal/store"
)

// A server instance is bound to one workspace (its database, scheduler, bus,
// sockets and push dispatcher). A future account resolver can map a signed-in
// member to that workspace without making a device ID the person's identity.
type authInfo struct {
	WorkspaceID string
	SubjectID   string
	TokenID     string
	Role        string
	DeviceID    *string
}

type identityResolver interface {
	Resolve(credential string) (*authInfo, error)
}

type localIdentity struct {
	store *store.Store
}

func (local localIdentity) Resolve(raw string) (*authInfo, error) {
	db := local.store
	tok, err := db.FindToken(store.HashToken(raw))
	if err != nil || tok == nil || tok.RevokedAt != nil {
		return nil, err
	}
	a := &authInfo{WorkspaceID: db.WorkspaceID(), TokenID: tok.ID, SubjectID: tok.ID, Role: tok.Kind, DeviceID: tok.DeviceID}
	switch tok.Kind {
	case "admin":
		// Explicit or pre-upgrade CLI credentials. New installations use pairing.
	case "agent":
		_ = db.TouchAgent(tok.ID)
	case "device", "manager":
		if tok.DeviceID == nil {
			return nil, nil
		}
		d, err := db.GetDevice(*tok.DeviceID)
		if errors.Is(err, store.ErrDeviceNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if d.RevokedAt != nil {
			return nil, nil
		}
		a.SubjectID = d.ID
		if tok.Kind == "manager" {
			if !d.IsAdmin {
				return nil, nil
			}
			a.Role = "admin"
		}
		_ = db.TouchDevice(d.ID)
	default:
		return nil, nil
	}
	return a, nil
}

// The workspace comes from the trusted resolver and must match this handler.
// Never accept the scope or role from a URL parameter, header or pairing body.
func (srv *Server) resolveToken(raw string) (*authInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 {
		return nil, nil
	}
	a, err := srv.identities.Resolve(raw)
	if err != nil || a == nil {
		return nil, err
	}
	if a.WorkspaceID != srv.workspaceID || a.SubjectID == "" || (a.Role == "device" && a.DeviceID == nil) {
		return nil, nil
	}
	return a, nil
}
