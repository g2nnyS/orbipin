package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestWorkspaceBoundaryAndNativeOnlyServer(t *testing.T) {
	a, b := newTestEnv(t), newTestEnv(t)
	one, two := a.store.WorkspaceID(), b.store.WorkspaceID()
	if one == "" || two == "" || one == two {
		t.Fatal("workspace IDs must be distinct")
	}
	manager := a.pairWithCode(a.managementCode(false), true)
	second := b.pairWithCode(b.managementCode(false), true)
	for _, path := range []string{"/", "/index.html", "/settings", "/programs", "/assets/unknown.js"} {
		status, data := a.raw("GET", path, "", nil)
		if status != 404 || strings.Contains(string(data), "<html") {
			t.Errorf("unexpected UI response from %s", path)
		}
	}
	a.mustStatus(401, "GET", "/api/v1/devices", second.ManagementToken, nil)
	b.mustStatus(401, "GET", "/api/v1/programs", manager.ManagementToken, nil)
	b.mustStatus(401, "GET", "/api/v1/device/state", manager.Token, nil)
	a.mustStatus(201, "POST", "/api/v1/surfaces", manager.ManagementToken, plainCard("widget"))
	cards := b.mustStatus(200, "GET", "/api/v1/device/state", second.Token, nil)
	if len(cards["surfaces"].([]any)) != 0 || cards["workspaceId"] != two {
		t.Fatal("wrong workspace or card visibility")
	}
	a.restart()
	if a.store.WorkspaceID() != one {
		t.Fatal("workspace changed after restart")
	}
	me := a.mustStatus(200, "GET", "/api/v1/settings", manager.ManagementToken, nil)
	if me["workspaceId"] != one {
		t.Fatal("settings scope mismatch")
	}
}

func TestPrivateManagementRequestsAndPermanentCardDeletion(t *testing.T) {
	e := newTestEnv(t)
	owner := e.pairWithCode(e.managementCode(false), true)
	agent := e.newAgentToken("test")
	path := "/api/v1/cards/removed"
	e.mustStatus(404, "GET", path, owner.ManagementToken, nil)
	sf := e.mustStatus(201, "POST", "/api/v1/surfaces", agent, plainCard("widget"))
	card := "/api/v1/cards/" + sf["cardId"].(string)
	e.mustStatus(403, "DELETE", card, agent, nil)
	e.mustStatus(204, "DELETE", card, owner.Token, nil)
	e.mustStatus(404, "GET", "/api/v1/surfaces/"+sf["id"].(string), agent, nil)
	e.mustStatus(400, "PATCH", card, owner.ManagementToken, `{"removed":false}`)
	wsURL := "ws" + strings.TrimPrefix(e.httpSrv.URL, "http") + "/api/v1/ws?token=" + owner.ManagementToken
	c, r, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if c != nil {
		c.Close()
	}
	if err == nil || r == nil || r.StatusCode != http.StatusUnauthorized {
		t.Fatal("privileged query credentials were accepted")
	}
	r.Body.Close()
}

func TestPairingBudgetKeepsRecoveryAvailable(t *testing.T) {
	e := newTestEnv(t)
	for range 12 {
		e.expectInvalidCode("000000")
	}
	e.mustStatus(429, "POST", "/api/v1/pair", "", map[string]string{"code": "000000", "platform": "ios"})
	e.pairWithCode(e.managementCode(false), true)
}
