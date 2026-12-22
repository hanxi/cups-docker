package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cups-web/internal/ipp"
	"github.com/gorilla/mux"
)

func deploymentMode() string {
	return os.Getenv("CUPS_WEB_DEPLOYMENT")
}

func localDevicesAvailable() bool {
	mode := deploymentMode()
	return !webLite && mode != "fnos-web" && mode != "docker-web"
}

func deploymentFeature(handler http.HandlerFunc, feature string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		available := localDevicesAvailable()
		if feature == "scan" {
			available = scanningEnabled()
		}
		if !available || (deploymentMode() == "fnos-aio" && feature == "install") {
			writeJSONError(w, http.StatusNotImplemented, "feature unavailable in this deployment")
			return
		}
		handler(w, r)
	}
}

func validateBundledPPD(content []byte) error {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), ":")
		key = strings.ToLower(strings.TrimSpace(key))
		if strings.HasPrefix(key, "*foomatic") || strings.HasPrefix(key, "*cupsportmonitor") {
			return fmt.Errorf("unsupported PPD directive: %s", key)
		}
		switch key {
		case "*cupsfilter", "*cupsfilter2", "*cupsprefilter":
			value, quoted := strings.CutPrefix(strings.TrimSpace(value), `"`)
			value, closed := strings.CutSuffix(value, `"`)
			fields := strings.Fields(value)
			count := 3
			if key == "*cupsfilter2" {
				count = 4
			}
			if !ok || !quoted || !closed || len(fields) != count {
				return fmt.Errorf("invalid PPD filter declaration: %s", key)
			}
			filter := fields[len(fields)-1]
			if filter == "-" {
				continue
			}
			if !fnosQueueName.MatchString(filter) || filter == "foomatic-rip" {
				return fmt.Errorf("unsupported PPD filter: %s", filter)
			}
			path := filepath.Join("/usr/lib/cups/filter", filter)
			info, err := os.Stat(path)
			if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
				return fmt.Errorf("missing bundled PPD filter: %s", filter)
			}
		}
	}
	return scanner.Err()
}

var fnosQueueName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func fnosQueuesHandler(w http.ResponseWriter, r *http.Request) {
	if deploymentMode() != "fnos-aio" {
		writeJSONError(w, http.StatusNotFound, "queue sharing unavailable")
		return
	}
	printers, err := ipp.ListPrinters("localhost")
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "failed to list CUPS queues")
		return
	}
	state, _ := os.ReadFile("/run/cups-web/sharing")
	writeJSON(w, map[string]any{"queues": printers, "sharing": strings.TrimSpace(string(state))})
}

func fnosQueueSharingHandler(w http.ResponseWriter, r *http.Request) {
	if deploymentMode() != "fnos-aio" {
		writeJSONError(w, http.StatusNotFound, "queue sharing unavailable")
		return
	}
	name := mux.Vars(r)["name"]
	var body struct {
		Shared *bool `json:"shared"`
	}
	if !fnosQueueName.MatchString(name) || strings.HasPrefix(name, "-") ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.Shared == nil {
		writeJSONError(w, http.StatusBadRequest, "valid queue name and shared flag required")
		return
	}
	printers, err := ipp.ListPrinters("localhost")
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "failed to list CUPS queues")
		return
	}
	for _, printer := range printers {
		if printer.Name != name {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "lpadmin", "-p", name, "-o", "printer-is-shared="+strconv.FormatBool(*body.Shared)).Run(); err != nil {
			writeJSONError(w, http.StatusBadGateway, "failed to update CUPS queue")
			return
		}
		writeJSON(w, body)
		return
	}
	writeJSONError(w, http.StatusNotFound, "unknown CUPS queue")
}
