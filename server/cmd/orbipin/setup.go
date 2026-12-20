package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/boombuler/barcode/qr"
	"github.com/orbipin/orbipin/server/internal/store"
)

type console struct {
	out, err    io.Writer
	interactive bool
}

func (c console) startup(st *store.Store, o options) error {
	state, err := st.SetupState()
	if err != nil {
		return fmt.Errorf("read setup state: %w", err)
	}
	if state.Initialized || state.LegacyAdmin {
		return nil
	}
	if o.adminToken != "" {
		_, _, err := st.EnsureAdminToken(o.adminToken)
		return err
	}
	if state.Pending || !c.interactive {
		if state.Pending {
			fmt.Fprintln(c.err, "An existing one-time setup link is still valid.")
		}
		fmt.Fprintf(c.err, "To issue a new administrator link, run in a private terminal:\n  orbipin init -data-dir %q", o.dataDir)
		if o.publicURL != "" {
			if base, _, err := serverURL(o.publicURL, o.addr, lanIPv4); err == nil {
				fmt.Fprintf(c.err, " -public-url %q", base)
			}
		} else {
			fmt.Fprintf(c.err, " -addr %q", o.addr)
		}
		fmt.Fprintln(c.err, "\nFor Docker or a reverse proxy, set -public-url to a URL reachable from the device.")
		return nil
	}
	return c.issueLink(st, o, false)
}

func (c console) issueLink(st *store.Store, o options, recovery bool) error {
	server, warning, err := serverURL(o.publicURL, o.addr, lanIPv4)
	if err != nil {
		return err
	}
	code, expires, err := st.IssueSetupCode(recovery)
	if err != nil {
		return err
	}
	link := "orbipin://setup?server=" + url.QueryEscape(server) + "&code=" + url.QueryEscape(code)
	if warning != "" {
		fmt.Fprintln(c.err, warning)
	}
	if recovery {
		fmt.Fprintln(c.out, "Recover OrbiPin. Pairing this device will revoke previous administrator devices and administrator tokens.")
	} else {
		fmt.Fprintln(c.out, "Pair your first OrbiPin administrator device.")
	}
	fmt.Fprintf(c.out, "Scan the QR code or open the link on your device. Keep it private.\nValid once for 10 minutes, until %s.\n", time.UnixMilli(expires).Format(time.RFC3339))
	if graphic, err := terminalQR(link, c.interactive); err == nil {
		fmt.Fprint(c.out, graphic)
	} else {
		fmt.Fprintln(c.err, "Could not render a QR code. Open the setup link instead.")
	}
	_, err = fmt.Fprintln(c.out, link)
	return err
}

// Use a caller-supplied external address whenever possible. A wildcard bind
// identifies no specific route, especially inside Docker or behind a proxy.
func serverURL(publicURL, addr string, localIP func() string) (string, string, error) {
	publicURL = strings.TrimSpace(publicURL)
	if publicURL != "" {
		u, err := url.Parse(publicURL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return "", "", errors.New("-public-url must be an absolute HTTP(S) URL without credentials, query or fragment")
		}
		if port := u.Port(); port != "" && !validPort(port) {
			return "", "", errors.New("invalid -public-url port")
		}
		return strings.TrimRight(u.String(), "/"), "", nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !validPort(port) {
		return "", "", errors.New("cannot infer a reachable URL from -addr. Set -public-url to your server's HTTP(S) URL")
	}
	if host == "" || net.ParseIP(host).IsUnspecified() {
		host = localIP()
		if host == "" {
			host = "127.0.0.1"
		}
	}
	inferred := (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}).String()
	warning := "Inferred " + inferred + ". If this address is unreachable from your device, set -public-url and issue a new link."
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		warning = "Inferred " + inferred + " (this computer only). To pair a phone, use a reachable listener and set -public-url."
	}
	return inferred, warning, nil
}

func validPort(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

func lanIPv4() string {
	addresses, _ := net.InterfaceAddrs()
	for _, addr := range addresses {
		if network, ok := addr.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
			return network.IP.String()
		}
	}
	return ""
}

// Half-blocks draw two square modules per terminal row. Keep a four-module
// quiet zone on every side, including when the bottom row has one pixel.
func terminalQR(link string, ansi bool) (string, error) {
	symbol, err := qr.Encode(link, qr.M, qr.Unicode)
	if err != nil {
		return "", err
	}
	const margin = 4
	side := symbol.Bounds().Dx()
	ink := func(x, y int) int {
		if x < 0 || y < 0 || x >= side || y >= side {
			return 0
		}
		r, _, _, _ := symbol.At(x, y).RGBA()
		if r == 0 {
			return 1
		}
		return 0
	}
	var b strings.Builder
	blocks := []rune("█▄▀ ")
	if ansi {
		blocks = []rune(" ▀▄█")
	}
	for y := -margin; y < side+margin; y += 2 {
		if ansi {
			b.WriteString("\x1b[30;107m")
		}
		for x := -margin; x < side+margin; x++ {
			b.WriteRune(blocks[ink(x, y)+2*ink(x, y+1)])
		}
		if ansi {
			b.WriteString("\x1b[0m")
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
