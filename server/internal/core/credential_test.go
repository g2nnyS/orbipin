package core

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

type credentialData struct{ programData }

func (credentialData) ProgramSecret(program, version, name string) (string, bool, error) {
	return "unit-fixture-value", true, nil
}

func TestCredentialInjection(t *testing.T) {
	calls := 0
	h := &programHost{data: credentialData{}, program: store.ExecutionProgram{Permissions: model.Permissions{HTTP: []string{"one.test"}, Secrets: []string{"approved"}}}}
	h.client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer unit-fixture-value" {
			t.Fatal("missing authorization")
		}
		body := "ok"
		if r.URL.Path == "/echo" {
			body = r.Header.Get("Authorization")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"/follow"}, "Echo": []string{r.Header.Get("Authorization")}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	opts := map[string]any{"credential": map[string]any{"name": "approved"}}
	if res, err := h.Fetch(t.Context(), "https://one.test", opts); err != nil || res["headers"].(map[string]string)["Echo"] != "" || calls != 1 {
		t.Fatal("redirect or credential echo", err)
	}
	for _, u := range []string{"http://one.test", "https://one.test:8443", "https://two.test", "https://one.test/echo"} {
		if _, err := h.Fetch(t.Context(), u, opts); err == nil {
			t.Fatal("accepted", u)
		}
	}
	h.program.Permissions.HTTP = []string{".test"}
	if _, err := h.Fetch(t.Context(), "https://one.test", opts); err == nil {
		t.Fatal("accepted a suffix")
	}
	if calls != 2 {
		t.Fatalf("sent %d requests", calls)
	}
}
