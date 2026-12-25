package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"
)

func scanningEnabled() bool { return localDevicesAvailable() || useCUPSAgent() }

// agentProtocol 是 agent 能力上报的协议版本。
//
// 不要提升这个数字：已发布的 Web 只接受 protocol 1，agent 一旦报更高版本，
// 「旧 Web + 新 agent」会把 /v1/capabilities 判为不可用，hardwareCapabilities
// 返回零值，路由守卫随之挡掉驱动页与扫描页。driverInstall / cupsClient 是
// protocol 1 的可选扩展字段：旧 Web 的结构体会忽略未知字段，新 Web 按需读取。
const agentProtocol = 1

type agentCapabilities struct {
	Protocol int  `json:"protocol"`
	Drivers  bool `json:"drivers"`
	Scanning bool `json:"scanning"`
	// 以下两个是可选扩展字段，仅供排障与后续使用；agent 未上报时为 false。
	DriverInstall bool `json:"driverInstall"`
	CupsClient    bool `json:"cupsClient"`
}

func agentCapabilitiesHandler(w http.ResponseWriter, r *http.Request) {
	_, err := exec.LookPath("scanimage")
	writeJSON(w, agentCapabilities{
		Protocol:      agentProtocol,
		Drivers:       true,
		Scanning:      err == nil,
		DriverInstall: driverScriptsAvailable(),
		CupsClient:    cupsClientAvailable(),
	})
}

func hardwareCapabilities(ctx context.Context) agentCapabilities {
	if !useCUPSAgent() {
		available := localDevicesAvailable()
		return agentCapabilities{
			Protocol:      agentProtocol,
			Drivers:       available,
			Scanning:      available,
			DriverInstall: available && driverScriptsAvailable(),
			CupsClient:    cupsClientAvailable(),
		}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var caps agentCapabilities
	if err := agentGet(ctx, "capabilities", &caps); err != nil || caps.Protocol != agentProtocol {
		return agentCapabilities{}
	}
	return caps
}

func agentTransport(socket string, timeout time.Duration) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", socket)
		},
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       60 * time.Second,
	}
}

var scanTransport = agentTransport(agentSocketPath(), maxScanJobTimeout)

func agentRequest(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://cups-agent/v1/"+path, body)
	if err != nil {
		return nil, err
	}
	resp, err := scanTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("cups-agent: %s %s", resp.Status, msg)
	}
	return resp, nil
}

func agentGet(ctx context.Context, path string, dst any) error {
	resp, err := agentRequest(ctx, "GET", path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(dst)
}

// The caller never supplies command arguments or a filesystem path.
type agentPage struct {
	Device string
	Mode   string
	DPI    int
	Source string
	Format string
}

func agentPageHandler(w http.ResponseWriter, r *http.Request) {
	var page agentPage
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&page) != nil || decoder.Decode(&struct{}{}) != io.EOF || !supportedScanModes[page.Mode] || !supportedScanFormats[page.Format] {
		writeJSONError(w, 400, "invalid scan parameters")
		return
	}
	if _, err := parseResolution(strconv.Itoa(page.DPI)); err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), scanJobTimeout)
	defer cancel()
	devices, _, err := scanDeviceCacheGet(ctx, false)
	if err != nil || !scanDeviceExists(devices, page.Device) {
		writeJSONError(w, 404, "scanner unavailable")
		return
	}
	id, ok := tryAcquireScanDevice(page.Device)
	if !ok {
		writeJSONError(w, 409, "scanner busy")
		return
	}
	defer releaseScanDeviceByID(page.Device, id)
	dir, err := os.MkdirTemp("", "cups-scan-")
	if err != nil {
		writeJSONError(w, 500, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	path := dir + "/page." + page.Format
	logs := &scanBuffer{}
	if err := runScanimage(ctx, logs, page.Device, page.Mode, page.DPI, page.Source, page.Format, path); err != nil {
		writeJSONError(w, 500, err.Error()+" "+logs.String())
		return
	}
	w.Header().Set("X-Scan-Log", url.QueryEscape(truncateProbeDetail(logs.String())))
	http.ServeFile(w, r, path)
}

func fetchScanPage(ctx context.Context, logs *scanBuffer, page agentPage, output string) error {
	data, err := json.Marshal(page)
	if err != nil {
		return err
	}
	resp, err := agentRequest(ctx, "POST", "page", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	detail, _ := url.QueryUnescape(resp.Header.Get("X-Scan-Log"))
	fmt.Fprintln(logs, detail)
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, resp.Body)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
