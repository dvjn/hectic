package publicnet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestPublicAddresses(t *testing.T) {
	for addr, want := range map[string]bool{
		"93.184.215.14":           true,
		"2606:2800:21f:cb07::1":   true,
		"10.0.0.1":                false,
		"172.16.4.4":              false,
		"192.168.1.1":             false,
		"127.0.0.1":               false,
		"::1":                     false,
		"169.254.169.254":         false,
		"100.100.1.1":             false,
		"0.0.0.0":                 false,
		"fd00::1":                 false,
		"fe80::1":                 false,
		"::ffff:10.0.0.1":         false,
		"198.51.100.7":            false,
		"224.0.0.1":               false,
		"64:ff9b::a00:1":          false,
		"2001:db8::1":             false,
		"::ffff:93.184.215.14":    true,
		"2002:a00:1::1":           false,
		"240.1.2.3":               false,
		"255.255.255.255":         false,
		"100.64.0.1":              false,
		"192.0.2.1":               false,
		"203.0.113.9":             false,
		"198.18.0.1":              false,
		"64:ff9b:1::1":            false,
		"100::1":                  false,
		"2001::1":                 false,
		"ff02::1":                 false,
		"::":                      false,
		"::ffff:127.0.0.1":        false,
		"2a00:1450:4001:80b::200": true,
	} {
		if got := Public(netip.MustParseAddr(addr), false); got != want {
			t.Errorf("Public(%s) = %v, want %v", addr, got, want)
		}
	}
	if !Public(netip.MustParseAddr("127.0.0.1"), true) {
		t.Error("loopback should be allowed when asked for")
	}
}

func TestTransportRefusesThisMachine(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer server.Close()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	_, err := (&http.Client{Transport: Transport(false, time.Second)}).Do(req)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("got %v, want ErrBlocked", err)
	}

	res, err := (&http.Client{Transport: Transport(true, time.Second)}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}
