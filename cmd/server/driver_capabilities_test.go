package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// withDriverLayout 把驱动脚本目录与 driver-install/driver-remove 指向临时目录，
// 让能力推导可以在不依赖镜像布局的情况下测试。
func withDriverLayout(t *testing.T, scripts []string, commands bool) {
	t.Helper()
	dir := t.TempDir()
	scriptDir := filepath.Join(dir, "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range scripts {
		if err := os.WriteFile(filepath.Join(scriptDir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	install := filepath.Join(dir, "driver-install")
	remove := filepath.Join(dir, "driver-remove")
	if commands {
		for _, path := range []string{install, remove} {
			if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	oldScripts, oldInstall, oldRemove := driverScriptsDir, driverInstallBinary, driverRemoveBinary
	driverScriptsDir, driverInstallBinary, driverRemoveBinary = scriptDir, install, remove
	t.Cleanup(func() {
		driverScriptsDir, driverInstallBinary, driverRemoveBinary = oldScripts, oldInstall, oldRemove
	})
}

func TestDriverScriptsAvailable(t *testing.T) {
	t.Run("scripts and commands present", func(t *testing.T) {
		withDriverLayout(t, []string{"install-demo.sh"}, true)
		if !driverScriptsAvailable() {
			t.Fatal("expected driver scripts to be available")
		}
	})
	t.Run("commands missing", func(t *testing.T) {
		withDriverLayout(t, []string{"install-demo.sh"}, false)
		if driverScriptsAvailable() {
			t.Fatal("missing driver-install must disable installation")
		}
	})
	t.Run("no install script", func(t *testing.T) {
		withDriverLayout(t, []string{"remove-demo.sh", "driver-install.sh"}, true)
		if driverScriptsAvailable() {
			t.Fatal("only install-*.sh counts as an installable driver")
		}
	})
	t.Run("empty scripts directory", func(t *testing.T) {
		withDriverLayout(t, nil, true)
		if driverScriptsAvailable() {
			t.Fatal("empty script directory must disable installation")
		}
	})
}

func TestLocalDriverCapabilities(t *testing.T) {
	t.Run("detect follows lpinfo only", func(t *testing.T) {
		withDriverLayout(t, nil, false)
		t.Setenv("CUPS_WEB_DEPLOYMENT", "")
		t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "lpinfo"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		caps := localDriverCapabilities()
		if !caps.Detect {
			t.Fatal("detect only needs lpinfo")
		}
		if caps.CupsClient {
			t.Fatalf("cupsClient must stay false while lpadmin is missing: %+v", caps)
		}
	})
	t.Run("standalone binary", func(t *testing.T) {
		withDriverLayout(t, nil, false)
		t.Setenv("CUPS_WEB_DEPLOYMENT", "")
		t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")
		caps := localDriverCapabilities()
		if caps.Install || caps.UploadDeb {
			t.Fatalf("standalone deployment must not install drivers: %+v", caps)
		}
		if !caps.UploadPPD {
			t.Fatal("PPD upload stays available")
		}
		if caps.Reason != reasonScriptsMissing {
			t.Fatalf("reason = %q, want %q", caps.Reason, reasonScriptsMissing)
		}
	})
	t.Run("host install opt-in", func(t *testing.T) {
		withDriverLayout(t, nil, false)
		t.Setenv("CUPS_WEB_DEPLOYMENT", "")
		t.Setenv("CUPS_DRIVER_HOST_INSTALL", "1")
		caps := localDriverCapabilities()
		if caps.Install {
			t.Fatal("opt-in must not fake script-based installation")
		}
		if !caps.UploadDeb || caps.Reason != reasonHostOptIn {
			t.Fatalf("unexpected capabilities: %+v", caps)
		}
	})
	t.Run("container image", func(t *testing.T) {
		withDriverLayout(t, []string{"install-demo.sh"}, true)
		t.Setenv("CUPS_WEB_DEPLOYMENT", "")
		t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")
		caps := localDriverCapabilities()
		if !caps.Install || !caps.UploadDeb || caps.Reason != "" {
			t.Fatalf("unexpected capabilities: %+v", caps)
		}
	})
	t.Run("fnOS stays PPD only", func(t *testing.T) {
		withDriverLayout(t, []string{"install-demo.sh"}, true)
		t.Setenv("CUPS_WEB_DEPLOYMENT", "fnos-aio")
		t.Setenv("CUPS_DRIVER_HOST_INSTALL", "1")
		caps := localDriverCapabilities()
		if caps.Install || caps.UploadDeb || caps.Reason != reasonBundledOnly {
			t.Fatalf("unexpected capabilities: %+v", caps)
		}
	})
}

func TestDriverListReportsCapabilities(t *testing.T) {
	withDriverLayout(t, nil, false)
	t.Setenv("CUPS_WEB_DEPLOYMENT", "")
	t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")
	w := httptest.NewRecorder()
	adminListDriversHandler(w, httptest.NewRequest("GET", "/api/admin/drivers", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var payload struct {
		Capabilities driverCapabilitiesView `json:"capabilities"`
		Drivers      []DriverStatus         `json:"drivers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Capabilities.Install || len(payload.Drivers) == 0 {
		t.Fatalf("unexpected payload: %+v", payload.Capabilities)
	}
}

func TestDriverHandlersRejectMissingScripts(t *testing.T) {
	withDriverLayout(t, nil, false)
	t.Setenv("CUPS_WEB_DEPLOYMENT", "")
	t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")

	t.Run("install", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminInstallDriverHandler(w, httptest.NewRequest("POST", "/api/admin/drivers/install",
			strings.NewReader(`{"name":"canon-capt"}`)))
		if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), msgDriverScriptsMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("remove", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminRemoveDriverHandler(w, httptest.NewRequest("POST", "/api/admin/drivers/remove",
			strings.NewReader(`{"name":"canon-capt"}`)))
		if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), msgDriverScriptsMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("setup with vendor driver", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminSetupPrinterHandler(w, httptest.NewRequest("POST", "/api/admin/drivers/setup",
			strings.NewReader(`{"deviceUri":"usb://Demo/Printer","driverName":"canon-capt"}`)))
		if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), msgDriverScriptsMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("deb upload", func(t *testing.T) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "vendor.deb")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("not a real package")); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/admin/drivers/upload", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		adminUploadDriverHandler(w, r)
		if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), msgDebUploadUnavailable) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
}

// 缺 cups-client 时三个接口都要给出可行动的错误，而不是笼统的 500。
func TestCUPSClientGates(t *testing.T) {
	withDriverLayout(t, nil, false)
	t.Setenv("CUPS_WEB_DEPLOYMENT", "")
	t.Setenv("CUPS_DRIVER_HOST_INSTALL", "")
	t.Setenv("PATH", t.TempDir()) // 空目录：lpinfo / lpadmin 都找不到

	t.Run("detect", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminDetectPrintersHandler(w, httptest.NewRequest("GET", "/api/admin/drivers/detect", nil))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), msgLPInfoMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("ppd candidates", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminListPPDCandidatesHandler(w, httptest.NewRequest("GET", "/api/admin/drivers/ppds?deviceUri=usb://Demo/Printer", nil))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), msgLPInfoMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
	t.Run("setup without vendor driver", func(t *testing.T) {
		w := httptest.NewRecorder()
		adminSetupPrinterHandler(w, httptest.NewRequest("POST", "/api/admin/drivers/setup",
			strings.NewReader(`{"deviceUri":"usb://Demo/Printer"}`)))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), msgLPAdminMissing) {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
	})
}

func TestAgentSocketConfiguration(t *testing.T) {
	t.Setenv("CUPS_AGENT_SOCKET", "")
	if agentSocketPath() != defaultAgentSocket {
		t.Fatalf("default socket = %q", agentSocketPath())
	}
	t.Setenv("CUPS_AGENT_SOCKET", "  /tmp/custom-agent.sock ")
	if agentSocketPath() != "/tmp/custom-agent.sock" {
		t.Fatalf("configured socket = %q", agentSocketPath())
	}

	t.Setenv("CUPS_AGENT_SOCKET_MODE", "")
	if agentSocketMode() != 0o600 {
		t.Fatalf("default mode = %o", agentSocketMode())
	}
	t.Setenv("CUPS_AGENT_SOCKET_MODE", "0660")
	if agentSocketMode() != 0o660 {
		t.Fatalf("configured mode = %o", agentSocketMode())
	}
	for _, invalid := range []string{"nonsense", "1777", "999"} {
		t.Setenv("CUPS_AGENT_SOCKET_MODE", invalid)
		if agentSocketMode() != 0o600 {
			t.Fatalf("mode %q must fall back to 0600, got %o", invalid, agentSocketMode())
		}
	}
}

func TestAgentCapabilitiesHandlerReportsProtocol(t *testing.T) {
	w := httptest.NewRecorder()
	agentCapabilitiesHandler(w, httptest.NewRequest("GET", "/v1/capabilities", nil))
	var caps agentCapabilities
	if err := json.Unmarshal(w.Body.Bytes(), &caps); err != nil {
		t.Fatal(err)
	}
	if caps.Protocol != agentProtocol || !caps.Drivers {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if caps.DriverInstall != driverScriptsAvailable() || caps.CupsClient != cupsClientAvailable() {
		t.Fatalf("capabilities must reflect the local environment: %+v", caps)
	}
}

func TestAgentCapabilitiesProtocolCompatibility(t *testing.T) {
	if webLite {
		t.Skip("the Web Lite build never talks to a CUPS agent")
	}
	// protocol 必须一直是 1：旧 Web 只接受 1，升版会让「旧 Web + 新 agent」掉能力。
	// driverInstall / cupsClient 是 protocol 1 的可选扩展字段，Web 侧原样透传。
	cases := []struct {
		name        string
		body        string
		wantInstall bool
		wantClient  bool
		wantDrivers bool
	}{
		{"protocol 1 agent with extension fields", `{"protocol":1,"drivers":true,"scanning":true,"driverInstall":true,"cupsClient":true}`, true, true, true},
		{"legacy protocol 1 agent", `{"protocol":1,"drivers":true,"scanning":true}`, false, false, true},
		{"future protocol is rejected", `{"protocol":2,"drivers":true,"scanning":true,"driverInstall":true,"cupsClient":true}`, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.sock")
			ln, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, tc.body)
			})}
			go server.Serve(ln)
			defer server.Close()

			old := scanTransport
			scanTransport = agentTransport(path, time.Second)
			defer func() { scanTransport.CloseIdleConnections(); scanTransport = old }()

			t.Setenv("CUPS_WEB_DEPLOYMENT", "docker-web")
			t.Setenv("CUPS_AGENT", "1")
			caps := hardwareCapabilities(t.Context())
			if caps.Drivers != tc.wantDrivers || caps.DriverInstall != tc.wantInstall || caps.CupsClient != tc.wantClient {
				t.Fatalf("unexpected capabilities: %+v", caps)
			}
		})
	}
}

// agent socket 所在目录不能让 other 写入或进入：net.Listen 建出的 socket 是
// 0777&~umask，之后才 Chmod 收紧，目录权限是唯一能同时挡住「抢注同名 socket」
// 与「窗口期连接」的手段。
func TestServeCUPSAgentSocketPermissions(t *testing.T) {
	if webLite {
		t.Skip("the Web Lite build never runs a CUPS agent")
	}
	for _, perm := range []os.FileMode{0o777, 0o755, 0o701} {
		t.Run(fmt.Sprintf("directory %#o is refused", perm), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Chmod(dir, perm); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CUPS_AGENT_SOCKET", filepath.Join(dir, "agent.sock"))
			err := serveCUPSAgent()
			if err == nil || !strings.Contains(err.Error(), "other") {
				t.Fatalf("serveCUPSAgent() = %v, want a directory permission error", err)
			}
		})
	}
	t.Run("private directory is accepted", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		socket := filepath.Join(dir, "agent.sock")
		t.Setenv("CUPS_AGENT_SOCKET", socket)
		t.Setenv("CUPS_AGENT_SOCKET_MODE", "0600")
		go func() { _ = serveCUPSAgent() }()
		deadline := time.Now().Add(3 * time.Second)
		for {
			info, err := os.Stat(socket)
			if err == nil && info.Mode()&os.ModeSocket != 0 {
				if perm := info.Mode().Perm(); perm != 0o600 {
					t.Fatalf("socket mode = %#o, want 0600", perm)
				}
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("socket %s was not created: %v", socket, err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}
