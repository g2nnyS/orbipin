package core

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

// Invoke the socket control callback directly with synthetic resolution
// results. No DNS lookups or network connections are made by these tests.
func TestEgressValidatesEachCandidateBeforeConnect(t *testing.T) {
	policy, err := parseEgress("")
	if err != nil {
		t.Fatal(err)
	}
	policy.interfaces = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("1.2.3.4")}}, nil
	}
	control := policy.dialer("api.example.test:443").Control
	for _, address := range []string{"1.1.1.1:443", "[2606:4700:4700::1111]:443"} {
		if err := control("tcp", address, nil); err != nil {
			t.Fatalf("public destination %s: %v", address, err)
		}
	}
	for _, address := range []string{
		"1.2.3.4:443", "localhost:443", "0.0.0.0:443", "0.1.2.3:443", "127.0.0.1:443",
		"10.1.2.3:443", "172.16.42.1:443", "192.168.1.42:443", "169.254.1.1:443",
		"100.64.1.1:443", "192.0.2.1:443", "198.18.0.1:443", "203.0.113.2:443",
		"224.0.0.1:443", "255.255.255.255:443", "[::]:443", "[::1]:443",
		"[::ffff:127.0.0.1]:443", "[::ffff:192.168.1.42]:443", "[fd12:3456::1]:443",
		"[fe80::1%en0]:443", "[ff02::1]:443", "[2001:db8::1]:443", "[2002::1]:443",
	} {
		if err := control("tcp", address, nil); err == nil {
			t.Errorf("accepted restricted destination %s", address)
		}
	}
	policy.interfaces = func() ([]net.Addr, error) { return nil, errors.New("unavailable") }
	if err := control("tcp", "1.1.1.1:443", nil); err == nil {
		t.Fatal("could not verify local interfaces but allowed connection")
	}
	tr, ok := publicFetchClient.Transport.(*http.Transport)
	if !ok || tr.DialContext == nil || tr.Proxy != nil || tr.DialTLSContext != nil {
		t.Fatal("default client must apply socket checks to HTTP and HTTPS and must not use an environment proxy")
	}
}

func TestEgressLANExceptionsAreExactAndPrivate(t *testing.T) {
	for _, entry := range []string{"*", "*.local:80", ".local:80", "localhost:8080", "127.0.0.1:80", "169.254.0.2:80", "nas.local", "nas.local:0", "nas.local:65536", "nas.local:http", "http://nas.local:80", "nas.local:80,"} {
		if _, err := NewFetchClient(entry); err == nil {
			t.Errorf("accepted exception %q", entry)
		}
	}
	policy, err := parseEgress("NAS.local:8080, 10.20.1.4:443")
	if err != nil {
		t.Fatal(err)
	}
	policy.interfaces = func() ([]net.Addr, error) { return []net.Addr{&net.IPNet{IP: net.ParseIP("10.20.1.2")}}, nil }
	for _, tc := range []struct {
		host, peer string
		allow      bool
	}{
		{"nas.local:8080", "10.20.1.3:8080", true},
		{"NAS.local:8080", "[fd00::1]:8080", true},
		{"10.20.1.4:443", "10.20.1.4:443", true},
		{"nas.local:80", "10.20.1.3:80", false},
		{"nas.local:8080", "10.20.1.3:8090", false},
		{"other.nas.local:8080", "10.20.1.3:8080", false},
		{"alias.local:443", "10.20.1.4:443", false},
		{"nas.local:8080", "127.0.0.1:8080", false},
		{"nas.local:8080", "169.254.1.1:8080", false},
		{"nas.local:8080", "10.20.1.2:8080", false},
	} {
		err := policy.dialer(tc.host).Control("tcp", tc.peer, nil)
		if (err == nil) != tc.allow {
			t.Errorf("host %s peer %s, allow=%v: %v", tc.host, tc.peer, tc.allow, err)
		}
	}
}

func TestFetchRedirectDropsCredentialsAcrossOriginsAndSubsequentHops(t *testing.T) {
	targets := []string{
		"https://one.example.test/start",
		"https://one.example.test/same",
		"https://sub.one.example.test/landing",
		"https://sub.one.example.test/again",
		"https://one.example.test/return",
	}
	calls := 0
	client := &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if calls >= len(targets) || req.URL.String() != targets[calls] {
			t.Fatal("unexpected redirect chain")
		}
		if calls < 2 {
			if req.Header.Get("Authorization") == "" || req.Header.Get("X-Api-Key") == "" {
				t.Fatal("same-origin headers were dropped")
			}
		} else {
			for _, name := range []string{"Authorization", "Cookie", "X-Api-Key", "Referer", "Proxy-Authorization"} {
				if req.Header.Get(name) != "" {
					t.Fatalf("%s leaked on redirect %d", name, calls)
				}
			}
		}
		calls++
		response := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}
		if calls < len(targets) {
			response.StatusCode = 302
			response.Header.Set("Location", targets[calls])
		}
		return response, nil
	})}
	h := programHost{
		client:  client,
		program: store.ExecutionProgram{Permissions: model.Permissions{HTTP: []string{".example.test"}}},
	}
	headers := map[string]any{"Authorization": "test", "X-Api-Key": "test", "Cookie": "id=test", "Proxy-Authorization": "test"}
	if _, err := h.Fetch(t.Context(), targets[0], map[string]any{"headers": headers}); err != nil {
		t.Fatal(err)
	}
	if calls != len(targets) {
		t.Fatalf("got %d requests", calls)
	}
}

func TestFetchRejectsUnsafeRedirects(t *testing.T) {
	allowed := []string{"one.example.test", "two.example.test"}
	for _, tc := range []struct{ method, body, destination string }{
		{"GET", "", "http://one.example.test/downgrade"},
		{"GET", "", "https://elsewhere.test/"},
		{"GET", "", "https://user@two.example.test/"},
		{"POST", "", "https://two.example.test/"},
		{"GET", "sensitive", "https://two.example.test/"},
		{"PUT", "upload", "https://one.example.test:8443/"},
	} {
		original, err := http.NewRequest(tc.method, "https://one.example.test/start", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		target, err := http.NewRequest("GET", tc.destination, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkFetchRedirect(target, []*http.Request{original}, allowed); err == nil {
			t.Errorf("allowed %s redirect to %s", tc.method, tc.destination)
		}
	}
}
