package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cups-web/internal/auth"
)

func TestCUPSAgentSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	handler := cupsAgentHandler()
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Driver-User") != "admin" {
			t.Error("unexpected credentials")
		}
		handler.ServeHTTP(w, r)
	})}
	go server.Serve(ln)
	defer server.Close()
	proxy := newDriverProxy(path)
	for route, status := range map[string]int{"/api/admin/drivers": 200, "/api/admin/drivers/install": 405, "/api/admin/settings": 404, "/api/admin/drivers/queues": 404} {
		r := httptest.NewRequest("GET", route, nil)
		r.Header.Set("Cookie", "example=value")
		r.Header.Set("Authorization", "example")
		r.Header.Set("X-Driver-User", "forged")
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), auth.Session{Username: "admin"})))
		if w.Code != status {
			t.Errorf("%s: %d", route, w.Code)
		}
	}
}

func TestCUPSAgentDeployment(t *testing.T) {
	t.Setenv("CUPS_WEB_DEPLOYMENT", "docker-web")
	t.Setenv("CUPS_AGENT", "")
	if useCUPSAgent() {
		t.Fatal("unexpected external agent")
	}
	t.Setenv("CUPS_AGENT", "1")
	if useCUPSAgent() == webLite || localDevicesAvailable() {
		t.Fatal("incorrect deployment capabilities")
	}
}

func TestAgentScanPage(t *testing.T) {
	tools := newFakeScanTools(t)
	t.Setenv("CUPS_WEB_DEPLOYMENT", "")
	cache := defaultScanDeviceCache
	defaultScanDeviceCache = newScanDeviceCacheFromEnv()
	defer func() { defaultScanDeviceCache = cache }()
	path := filepath.Join(tools.dir, "a.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: cupsAgentHandler()}
	go server.Serve(ln)
	defer server.Close()
	old := scanTransport
	scanTransport = agentTransport(path, scanJobTimeout)
	defer func() { scanTransport.CloseIdleConnections(); scanTransport = old }()
	ctx := t.Context()
	var caps agentCapabilities
	if err := agentGet(ctx, "capabilities", &caps); err != nil || !caps.Scanning || !caps.Drivers || caps.Protocol != agentProtocol {
		t.Fatalf("caps=%+v err=%v", caps, err)
	}
	page := agentPage{"fake:flatbed", "Color", 200, "", "png"}
	output := filepath.Join(tools.dir, "result.png")
	logs := &scanBuffer{}
	if err := fetchScanPage(ctx, logs, page, output); err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(filepath.Join(tools.dir, "sample-1.png"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(expected, data) {
		t.Fatalf("unexpected scan result: %v", err)
	}
	for _, bad := range []agentPage{
		{"unknown", "Color", 200, "", "png"},
		{"fake:flatbed", "Color", 0, "", "png"},
		{"fake:flatbed", "Color", 200, "", "../bad"},
	} {
		if fetchScanPage(ctx, logs, bad, output) == nil {
			t.Fatalf("accepted invalid page %+v", bad)
		}
	}
	id, ok := tryAcquireScanDevice(page.Device)
	if !ok {
		t.Fatal("device was not released")
	}
	defer releaseScanDeviceByID(page.Device, id)
	if err := fetchScanPage(ctx, logs, page, output); err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("expected busy device: %v", err)
	}
}
