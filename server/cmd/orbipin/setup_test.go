package main

import (
	"bytes"
	"errors"
	"flag"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

func testServerDB(t *testing.T) (*store.Store, options) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "orbipin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, options{dataDir: dir, addr: ":8787", publicURL: "https://example.test/orbipin"}
}

func readSetupLink(t *testing.T, text, server string) string {
	t.Helper()
	if strings.Count(text, "orbipin://setup?") != 1 || !strings.Contains(text, "█") {
		t.Fatal("expected one setup link and QR code")
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	link, err := url.Parse(lines[len(lines)-1])
	if err != nil || link.Scheme != "orbipin" || link.Host != "setup" || link.Query().Get("server") != server {
		t.Fatal("invalid setup link")
	}
	code := link.Query().Get("code")
	if !strings.HasPrefix(code, store.SetupCodePrefix) {
		t.Fatal("invalid setup code")
	}
	return code
}

func TestStartupOnlyShowsCodeOnPrivateTerminal(t *testing.T) {
	st, o := testServerDB(t)
	var stdout, stderr bytes.Buffer
	c := console{out: &stdout, err: &stderr}
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || strings.Contains(stderr.String(), store.SetupCodePrefix) || !strings.Contains(stderr.String(), "orbipin init") {
		t.Fatal("noninteractive startup should only give the init command")
	}
	if state, err := st.SetupState(); err != nil || state != (store.SetupState{}) {
		t.Fatalf("noninteractive startup created credentials: %+v %v", state, err)
	}
	c.interactive = true
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	first := readSetupLink(t, stdout.String(), o.publicURL)
	stdout.Reset()
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || strings.Contains(stderr.String(), store.SetupCodePrefix) {
		t.Fatal("restart disclosed a link")
	}
	if _, err := st.PairDevice(first, model.Device{Platform: "ios"}); err != nil {
		t.Fatalf("restart displaced the printed link: %v", err)
	}
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatal("new link issued for existing administrator")
	}
	if _, err := os.Stat(filepath.Join(o.dataDir, "bootstrap-token")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected bootstrap-token")
	}
}

func TestExplicitInitAndRecoveryWhileServerDatabaseOpen(t *testing.T) {
	st, o := testServerDB(t)
	var stdout, stderr bytes.Buffer
	c := console{out: &stdout, err: &stderr}
	args := func(cmd string) []string {
		return []string{cmd, "-data-dir", o.dataDir, "-public-url", o.publicURL + "/"}
	}
	if err := run(args("init"), c); err != nil {
		t.Fatal(err)
	}
	first := readSetupLink(t, stdout.String(), o.publicURL)
	old, err := st.PairDevice(first, model.Device{Platform: "ios"})
	if err != nil || !old.Device.IsAdmin {
		t.Fatalf("init failed: %v", err)
	}
	stdout.Reset()
	if err := run(args("init"), c); !errors.Is(err, store.ErrSetupInitialized) || stdout.Len() != 0 {
		t.Fatalf("init after pairing: %v", err)
	}
	if err := run(args("recover"), c); err != nil {
		t.Fatal(err)
	}
	code := readSetupLink(t, stdout.String(), o.publicURL)
	if !strings.Contains(stdout.String(), "revoke") || strings.Contains(stderr.String(), store.SetupCodePrefix) {
		t.Fatal("missing recovery warning or secret in diagnostics")
	}
	if token, err := st.FindToken(store.HashToken(old.ManagementToken)); err != nil || token == nil || token.RevokedAt != nil {
		t.Fatalf("recovery revoked access before redemption: %v", err)
	}
	next, err := st.PairDevice(code, model.Device{Platform: "ios"})
	if err != nil || !next.Recovered || !next.Device.IsAdmin {
		t.Fatalf("recover failed: %v", err)
	}
	if token, err := st.FindToken(store.HashToken(old.ManagementToken)); err != nil || token != nil && token.RevokedAt == nil {
		t.Fatalf("old access survived recovery: %v", err)
	}
}

func TestLegacyAdminRemainsExplicitAndPrivate(t *testing.T) {
	st, o := testServerDB(t)
	const token = "explicit-admin-test-only"
	t.Setenv("ORBIPIN_ADMIN_TOKEN", token)
	var stdout, stderr bytes.Buffer
	if _, err := parseOptions([]string{"-help"}, &stderr); !errors.Is(err, flag.ErrHelp) || strings.Contains(stderr.String(), token) {
		t.Fatal("help output leaked the administrator token")
	}
	c := console{out: &stdout, err: &stderr, interactive: true}
	o.adminToken = token
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	o.adminToken = ""
	if err := c.startup(st, o); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || strings.Contains(stderr.String(), token) {
		t.Fatal("startup exposed a credential")
	}
	if admin, err := st.FindToken(store.HashToken(token)); err != nil || admin == nil || admin.Kind != "admin" {
		t.Fatalf("missing legacy admin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(o.dataDir, "bootstrap-token")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("legacy secret unnecessarily persisted")
	}
}

func TestSetupURLSelection(t *testing.T) {
	local := func() string { return "192.168.1.42" }
	for _, test := range []struct{ public, addr, want string }{
		{"https://example.test:8443/base/", ":9000", "https://example.test:8443/base"},
		{"", ":9090", "http://192.168.1.42:9090"},
		{"", "[::]:8787", "http://192.168.1.42:8787"},
		{"", "127.0.0.1:8787", "http://127.0.0.1:8787"},
		{"", "[::1]:8787", "http://[::1]:8787"},
	} {
		got, warning, err := serverURL(test.public, test.addr, local)
		if err != nil || got != test.want || (test.public == "") != (warning != "") {
			t.Errorf("address %q returned %q %q (%v)", test.addr, got, warning, err)
		}
	}
	for _, bad := range []string{"relative", "ftp://host", "https://", "https://host:0", "http://a:b@host", "https://host/?x=1", "https://host/#fragment"} {
		if _, _, err := serverURL(bad, ":8787", local); err == nil {
			t.Errorf("accepted malformed public URL %q", bad)
		}
	}
}

func TestTerminalQRCodeKeepsEveryModuleAndQuietZone(t *testing.T) {
	link := "orbipin://setup?server=https%3A%2F%2Fexample.test&code=op_setup_" + strings.Repeat("A", 43)
	symbol, err := qr.Encode(link, qr.M, qr.Unicode)
	if err != nil {
		t.Fatal(err)
	}
	side := symbol.Bounds().Dx()
	for _, ansi := range []bool{false, true} {
		output, err := terminalQR(link, ansi)
		if err != nil {
			t.Fatal(err)
		}
		chars := "█▄▀ "
		if ansi {
			chars = " ▀▄█"
			output = strings.NewReplacer("\x1b[30;107m", "", "\x1b[0m", "").Replace(output)
		}
		lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
		if len(lines) != (side+9)/2 {
			t.Fatal("terminal QR code height changed")
		}
		for row, line := range lines {
			modules := []rune(line)
			if len(modules) != side+8 {
				t.Fatal("terminal QR code width changed")
			}
			for col, ch := range modules {
				mask := slices.Index([]rune(chars), ch)
				for half := range 2 {
					x, y := col-4, 2*row+half-4
					dark := false
					if x >= 0 && x < side && y >= 0 && y < side {
						r, _, _, _ := symbol.At(x, y).RGBA()
						dark = r == 0
					}
					if mask < 0 || (mask&(1<<half) != 0) != dark {
						t.Fatalf("incorrect QR module at %d,%d", x, y)
					}
				}
			}
		}
	}
}
