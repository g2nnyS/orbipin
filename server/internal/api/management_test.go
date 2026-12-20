package api_test

import (
	"encoding/json"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/orbipin/orbipin/server/internal/model"
)

func (e *testEnv) managementCode(recovery bool) string {
	e.t.Helper()
	code, _, err := e.store.IssueSetupCode(recovery)
	if err != nil {
		e.t.Fatal(err)
	}
	return code
}

// Never include the response body in test failures: successful pairing returns
// both the widget's device credential and the app's private management proof.
func (e *testEnv) pairWithCode(code string, admin bool) model.Pairing {
	e.t.Helper()
	status, body := e.raw("POST", "/api/v1/pair", "", map[string]string{"code": code, "name": "Test phone", "platform": "ios"})
	var p model.Pairing
	if status != 200 || json.Unmarshal(body, &p) != nil || p.Device == nil || p.Device.ID == "" || p.Device.IsAdmin != admin {
		e.t.Fatalf("expected successful pairing with admin=%v, status=%d", admin, status)
	}
	if p.Token == "" || p.ManagementToken == "" || p.Token == p.ManagementToken {
		e.t.Fatal("pairing did not return separate credentials")
	}
	return p
}

func (e *testEnv) expectInvalidCode(code string) {
	e.t.Helper()
	status, out := e.do("POST", "/api/v1/pair", "", map[string]string{"code": code, "platform": "ios"})
	if status != 400 || errCode(out) != "invalid_code" {
		e.t.Fatalf("invalid pairing code returned %d", status)
	}
}

func (e *testEnv) inviteDevice(manager string) model.Pairing {
	e.t.Helper()
	invite := e.mustStatus(201, "POST", "/api/v1/pairing-codes", manager, nil)
	return e.pairWithCode(invite["code"].(string), false)
}

func TestManagementSetupSeparatesAccessAndProtectsLastAdmin(t *testing.T) {
	e := newTestEnv(t)
	setup := e.managementCode(false)
	owner := e.pairWithCode(setup, true)
	e.expectInvalidCode(setup)
	e.mustStatus(200, "GET", "/api/v1/devices", owner.ManagementToken, nil)
	e.mustStatus(200, "GET", "/api/v1/device/state", owner.Token, nil)
	e.mustStatus(403, "GET", "/api/v1/devices", owner.Token, nil)
	e.mustStatus(403, "POST", "/api/v1/pairing-codes", owner.Token, nil)
	e.mustStatus(403, "GET", "/api/v1/device/state", owner.ManagementToken, nil)
	e.mustStatus(403, "DELETE", "/api/v1/device/self", owner.ManagementToken, nil)

	// A legacy bootstrap credential does not count as a second admin device.
	conflict := e.mustStatus(409, "DELETE", "/api/v1/device/self", owner.Token, nil)
	if errCode(conflict) != "last_admin" {
		t.Fatalf("unexpected leave error: %s", errCode(conflict))
	}
	conflict = e.mustStatus(409, "PATCH", "/api/v1/devices/"+owner.Device.ID, testAdminToken, map[string]bool{"isAdmin": false})
	if errCode(conflict) != "last_admin" {
		t.Fatalf("unexpected demotion error: %s", errCode(conflict))
	}
	e.mustStatus(200, "GET", "/api/v1/device/state", owner.Token, nil)
	e.mustStatus(200, "GET", "/api/v1/devices", owner.ManagementToken, nil)
}

func TestManagementRoleChangesAndOrdinaryDeviceLeave(t *testing.T) {
	e := newTestEnv(t)
	owner := e.pairWithCode(e.managementCode(false), true)
	other := e.inviteDevice(owner.ManagementToken)
	path := "/api/v1/devices/" + other.Device.ID
	setAdmin := func(admin bool) {
		t.Helper()
		out := e.mustStatus(200, "PATCH", path, owner.ManagementToken, map[string]bool{"isAdmin": admin})
		if out["isAdmin"] != admin || out["id"] != other.Device.ID {
			t.Fatal("role change did not return the updated device")
		}
	}

	e.mustStatus(401, "GET", "/api/v1/devices", other.ManagementToken, nil)
	setAdmin(true)
	e.mustStatus(200, "GET", "/api/v1/devices", other.ManagementToken, nil)
	e.mustStatus(403, "GET", "/api/v1/devices", other.Token, nil)
	managerSocket := e.socket(other.ManagementToken)
	deviceSocket := e.socket(other.Token)
	setAdmin(false)
	expectClosed(t, managerSocket)
	e.mustStatus(401, "GET", "/api/v1/devices", other.ManagementToken, nil)
	state := e.mustStatus(200, "GET", "/api/v1/device/state", other.Token, nil)
	if state["device"].(map[string]any)["isAdmin"] != false {
		t.Fatal("demotion did not reach device state")
	}

	// Explicit promotion restores the same app proof without a new pairing.
	setAdmin(true)
	e.mustStatus(200, "GET", "/api/v1/devices", other.ManagementToken, nil)
	setAdmin(false)
	e.mustStatus(204, "DELETE", "/api/v1/device/self", other.Token, nil)
	expectClosed(t, deviceSocket)
	e.mustStatus(401, "GET", "/api/v1/device/state", other.Token, nil)
	e.mustStatus(401, "GET", "/api/v1/devices", other.ManagementToken, nil)
	e.mustStatus(200, "GET", "/api/v1/devices", owner.ManagementToken, nil)
}

func TestManagementRecoveryRetiresOnlyPreviousAdministrators(t *testing.T) {
	e := newTestEnv(t)
	owner := e.pairWithCode(e.managementCode(false), true)
	deputy := e.inviteDevice(owner.ManagementToken)
	other := e.inviteDevice(owner.ManagementToken)
	e.mustStatus(200, "PATCH", "/api/v1/devices/"+deputy.Device.ID, owner.ManagementToken, map[string]bool{"isAdmin": true})
	unused := e.mustStatus(201, "POST", "/api/v1/pairing-codes", owner.ManagementToken, nil)["code"].(string)
	agent := e.newAgentToken("counter-agent")
	p := e.mustStatus(201, "POST", "/api/v1/programs", agent, map[string]string{"name": "counter", "source": counterSource})
	program := "/api/v1/programs/" + p["id"].(string)
	e.mustStatus(202, "POST", program+"/run", agent, nil)
	executePending(t, e)
	e.mustStatus(202, "POST", program+"/run", agent, nil)

	retired := []*websocket.Conn{
		e.socket(testAdminToken), e.socket(owner.ManagementToken), e.socket(owner.Token),
		e.socket(deputy.ManagementToken), e.socket(deputy.Token),
	}
	surviving := []*websocket.Conn{e.socket(other.Token), e.socket(agent)}
	recovery := e.managementCode(true)
	// Issuing recovery is reversible until a replacement actually pairs.
	e.mustStatus(200, "GET", "/api/v1/devices", owner.ManagementToken, nil)
	e.mustStatus(200, "GET", "/api/v1/devices", testAdminToken, nil)
	replacement := e.pairWithCode(recovery, true)
	e.expectInvalidCode(recovery)
	e.expectInvalidCode(unused)
	for _, conn := range retired {
		expectClosed(t, conn)
	}
	for _, pair := range []model.Pairing{owner, deputy} {
		e.mustStatus(401, "GET", "/api/v1/device/state", pair.Token, nil)
		e.mustStatus(401, "GET", "/api/v1/devices", pair.ManagementToken, nil)
	}
	e.mustStatus(401, "GET", "/api/v1/devices", testAdminToken, nil)
	e.mustStatus(200, "GET", "/api/v1/devices", replacement.ManagementToken, nil)
	e.mustStatus(200, "GET", "/api/v1/device/state", replacement.Token, nil)
	e.mustStatus(401, "GET", "/api/v1/devices", other.ManagementToken, nil)

	// Both the original state and the run accepted before recovery survive.
	e.mustStatus(200, "GET", program, agent, nil)
	executePending(t, e)
	state := e.mustStatus(200, "GET", "/api/v1/device/state", other.Token, nil)
	cards := state["surfaces"].([]any)
	if len(cards) != 1 || firstText(cards[0].(map[string]any)["view"]) != "Run 2" {
		t.Fatal("running automation or its state was lost")
	}
	for _, conn := range surviving {
		for {
			var frame struct {
				Type    string
				Surface model.Surface
			}
			if err := conn.ReadJSON(&frame); err != nil {
				t.Fatalf("unrelated connection interrupted: %v", err)
			}
			if frame.Type == "surface.updated" && frame.Surface.Version == 2 {
				break
			}
		}
	}
	// Restarting uses the same persisted grants and revocations.
	for _, conn := range surviving {
		conn.Close()
	}
	e.restart()
	e.mustStatus(401, "GET", "/api/v1/devices", testAdminToken, nil)
	e.mustStatus(200, "GET", "/api/v1/devices", replacement.ManagementToken, nil)
	e.mustStatus(200, "GET", "/api/v1/device/state", other.Token, nil)
	e.mustStatus(200, "GET", program, agent, nil)
}
