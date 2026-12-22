package main

import (
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"cups-web/internal/auth"
	"github.com/gorilla/mux"
)

const agentSocket = "/run/cups-agent/agent.sock"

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

var driverProxy = newDriverProxy(agentSocket)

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
	if err := os.Remove(agentSocket); err != nil && !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", agentSocket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(agentSocket, 0600); err != nil {
		return err
	}
	server := http.Server{Handler: cupsAgentHandler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	return server.Serve(listener)
}
