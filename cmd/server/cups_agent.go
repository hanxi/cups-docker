package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cups-web/internal/auth"
	"github.com/gorilla/mux"
)

// defaultAgentSocket 是容器内的固定位置；CUPS_AGENT_SOCKET 允许把它指到别处
// （典型场景：单文件 Web 跑在宿主机，通过 bind mount 访问容器里的 agent）。
const defaultAgentSocket = "/run/cups-agent/agent.sock"

// agentSocketPath 返回 agent 的 Unix socket 路径。
func agentSocketPath() string {
	if path := strings.TrimSpace(os.Getenv("CUPS_AGENT_SOCKET")); path != "" {
		return path
	}
	return defaultAgentSocket
}

// agentSocketMode 返回 socket 权限，默认 0600（仅属主）。
// 放宽权限等于把 root 级驱动管理能力交给能访问该 socket 的进程，只在受控环境使用。
func agentSocketMode() os.FileMode {
	raw := strings.TrimSpace(os.Getenv("CUPS_AGENT_SOCKET_MODE"))
	if raw == "" {
		return 0o600
	}
	mode, err := strconv.ParseUint(raw, 8, 32)
	if err != nil || mode&^0o777 != 0 {
		log.Printf("CUPS_AGENT_SOCKET_MODE=%q 不是合法的八进制权限，回退到 0600", raw)
		return 0o600
	}
	return os.FileMode(mode)
}

func useCUPSAgent() bool {
	return !webLite && deploymentMode() == "docker-web" && os.Getenv("CUPS_AGENT") == "1"
}

// Both endpoints use the same allowlist. Only Web registers these routes
// beneath the authenticated admin router. The socket itself grants root-level
// driver management access and must be shared exclusively with trusted Web.
func registerDriverRoutes(router *mux.Router, agent bool) {
	register := func(path string, handler http.HandlerFunc, feature, method string) {
		if !agent {
			if useCUPSAgent() {
				handler = driverProxy.ServeHTTP
			} else {
				handler = deploymentFeature(handler, feature)
			}
		}
		router.HandleFunc(path, handler).Methods(method)
	}
	register("/drivers", adminListDriversHandler, "drivers", "GET")
	register("/drivers/install", adminInstallDriverHandler, "install", "POST")
	register("/drivers/hplip-plugin/prepare", adminPrepareHPLIPPluginHandler, "install", "POST")
	register("/drivers/hplip-plugin/install", adminInstallHPLIPPluginHandler, "install", "POST")
	register("/drivers/remove", adminRemoveDriverHandler, "install", "POST")
	register("/drivers/detect", adminDetectPrintersHandler, "drivers", "GET")
	register("/drivers/ppds", adminListPPDCandidatesHandler, "drivers", "GET")
	register("/drivers/upload", adminUploadDriverHandler, "drivers", "POST")
	register("/drivers/setup", adminSetupPrinterHandler, "drivers", "POST")
	if agent || useCUPSAgent() {
		register("/drivers/smb/test", smbTestHandler, "drivers", "POST")
		register("/drivers/smb/setup", smbSetupHandler, "drivers", "POST")
		register("/drivers/smb/models", smbModelsHandler, "drivers", "GET")
	}
	register("/drivers/jobs/{id:[A-Za-z0-9]+}", adminDriverJobHandler, "drivers", "GET")
}

var driverProxy = newDriverProxy(agentSocketPath())

func newDriverProxy(socket string) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Transport: agentTransport(socket, 120*time.Second),
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(&url.URL{Scheme: "http", Host: "cups-agent"})
			req.Out.Header = make(http.Header)
			req.Out.Header.Set("Content-Type", req.In.Header.Get("Content-Type"))
			req.Out.Header.Set("X-Driver-User", sessionUsername(req.In))
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("CUPS agent: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "CUPS agent unavailable")
		},
	}
}

func cupsAgentHandler() http.Handler {
	router := mux.NewRouter()
	router.HandleFunc("/v1/capabilities", agentCapabilitiesHandler).Methods("GET")
	router.HandleFunc("/v1/devices", scanListDevicesHandler).Methods("GET")
	router.HandleFunc("/v1/options", scanListOptionsHandler).Methods("GET")
	router.HandleFunc("/v1/probe", scanProbeDeviceHandler).Methods("GET")
	router.HandleFunc("/v1/page", agentPageHandler).Methods("POST")
	registerDriverRoutes(router.PathPrefix("/api/admin").Subrouter(), true)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Preserve the Web-authenticated username for existing audit logs.
		ctx := auth.WithSession(r.Context(), auth.Session{Username: r.Header.Get("X-Driver-User")})
		router.ServeHTTP(w, r.WithContext(ctx))
	})
}

func serveCUPSAgent() error {
	socket := agentSocketPath()
	dir := filepath.Dir(socket)
	// 单文件 agent 可能跑在还没有 /run/cups-agent 的宿主机上。
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// net.Listen 建出的 socket 是 0777&~umask，之后才 Chmod 收紧，中间有一个别人
	// 可能连上的窗口；目录对 other 可写时，别人还能抢先 bind 同名 socket 顶替 agent。
	// 两者都靠目录权限挡住：other 既不能进入目录（看不到 socket），也不能在里面
	// 写（无法抢注）。group 共享场景用 0750 目录 + CUPS_AGENT_SOCKET_MODE=0660。
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if perm := info.Mode().Perm(); perm&0o003 != 0 {
		return fmt.Errorf("agent socket 目录 %s 权限过宽（%#o）：other 不得有写或执行权限，否则别人可以抢注 %s 或在权限收紧前连上它，拿到 root 级驱动管理能力；请改用 0700 目录（group 共享用 0750 搭配 CUPS_AGENT_SOCKET_MODE=0660）", dir, perm, socket)
	}
	if err := os.Remove(socket); err != nil && !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(socket, agentSocketMode()); err != nil {
		return err
	}
	server := http.Server{Handler: cupsAgentHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	return server.Serve(listener)
}
