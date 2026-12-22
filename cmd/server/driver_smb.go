package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/OpenPrinting/goipp"
)

type smbPrinter struct {
	Server   string `json:"server"`
	Share    string `json:"share"`
	Domain   string `json:"domain"`
	Username string `json:"username"`
	Password string `json:"password"`
	Queue    string `json:"queue"`
	Model    string `json:"model"`
}

var runningCUPSAgent bool

func smbAvailable() bool {
	if !runningCUPSAgent {
		return false
	}
	_, err := exec.LookPath("smbclient")
	backend, statErr := os.Stat("/usr/lib/cups/backend/smb")
	return err == nil && statErr == nil && backend.Mode()&0111 != 0
}

var smbHostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9_-]{0,61}[a-zA-Z0-9])?$`)

func validSMBHost(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if !smbHostLabel.MatchString(part) {
			return false
		}
	}
	return true
}

func (p smbPrinter) valid() bool {
	if !validSMBHost(p.Server) || (p.Domain != "" && !validSMBHost(p.Domain)) {
		return false
	}
	for _, v := range []string{p.Share, p.Username, p.Password} {
		if v == "" || len(v) > 255 || strings.TrimSpace(v) != v || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return false
		}
	}
	return !strings.ContainsAny(p.Share+p.Username, "/\\") && p.Share != "." && p.Share != ".." && !strings.ContainsAny(p.Username, "%:")
}

func readSMBPrinter(w http.ResponseWriter, r *http.Request) (smbPrinter, bool) {
	var p smbPrinter
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(&struct{}{}) != io.EOF || !p.valid() {
		writeJSONError(w, 400, "smb_invalid")
		return smbPrinter{}, false
	}
	return p, true
}

// Credentials go through an anonymous stdin pipe. Never return Samba's output.
func (p smbPrinter) test(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "smbclient", "//"+p.Server+"/"+p.Share, "-A", "/dev/stdin", "-p", "445", "-t", "5", "-c", "quit")
	auth := "username = " + p.Username + "\npassword = " + p.Password + "\n"
	if p.Domain != "" {
		auth += "domain = " + p.Domain + "\n"
	}
	cmd.Stdin = strings.NewReader(auth)
	if cmd.Run() != nil {
		return errors.New("smb_unreachable")
	}
	return nil
}

func smbTestHandler(w http.ResponseWriter, r *http.Request) {
	p, ok := readSMBPrinter(w, r)
	if !ok {
		return
	}
	if err := p.test(r.Context()); err != nil {
		writeJSONError(w, 422, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func smbModelsHandler(w http.ResponseWriter, r *http.Request) {
	models, err := cachedPPDEntries(r.Context())
	if err != nil {
		writeJSONError(w, 503, "smb_models_failed")
		return
	}
	type item struct {
		Label string `json:"label"`
		Value string `json:"value"`
	}
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if query == "" || len(query) > 128 {
		writeJSONError(w, 400, "smb_invalid")
		return
	}
	items := make([]item, 0, 80)
	for _, m := range models {
		if strings.Contains(strings.ToLower(m.MakeModel+" "+m.Name), query) && validSMBModel(m.Name) {
			items = append(items, item{m.MakeModel, m.Name})
			if len(items) == 80 {
				break
			}
		}
	}
	writeJSON(w, items)
}

func validSMBModel(name string) bool {
	return name != "" && name != "everywhere" && name != "raw" && name != "__raw__" && ValidatePPDNameSyntax(name) == nil
}

func smbSetupHandler(w http.ResponseWriter, r *http.Request) {
	p, ok := readSMBPrinter(w, r)
	if !ok {
		return
	}
	if len(p.Queue) > 127 || !fnosQueueName.MatchString(p.Queue) || strings.HasPrefix(p.Queue, "-") || strings.HasPrefix(p.Queue, ".") || !validSMBModel(p.Model) {
		writeJSONError(w, 400, "smb_queue_invalid")
		return
	}
	job, busy := startDriverJob("setup", p.Queue, func(ctx context.Context, logs *safeBuffer) (map[string]any, error) {
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		models, err := cachedPPDEntries(ctx)
		if err != nil {
			return nil, errors.New("smb_models_failed")
		}
		for _, m := range models {
			if m.Name != p.Model {
				continue
			}
			if err := p.test(ctx); err != nil {
				return nil, err
			}
			if err := p.create(ctx); err != nil {
				return nil, err
			}
			fmt.Fprintln(logs, p.Queue)
			return map[string]any{"printerName": p.Queue}, nil
		}
		return nil, errors.New("smb_models_failed")
	})
	if job == nil {
		writeDriverJobBusy(w, busy)
		return
	}
	writeJSONStatus(w, 202, map[string]string{"jobId": job.id})
}

// Never pass the credential-bearing device URI to lpadmin or driver job logs.
// CUPS persists the URI in its protected printers.conf.
func (p smbPrinter) deviceURI() string {
	escape := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	host := p.Server
	if p.Domain != "" {
		host = p.Domain + "/" + host
	}
	return "smb://" + escape(p.Username) + ":" + escape(p.Password) + "@" + host + "/" + escape(p.Share)
}

func (p smbPrinter) create(ctx context.Context) error {
	transport := agentTransport("/run/cups/cups.sock", 30*time.Second)
	defer transport.CloseIdleConnections()
	failure := errors.New("smb_create_failed")
	for _, op := range []goipp.Op{goipp.OpGetPrinterAttributes, goipp.OpCupsAddModifyPrinter} {
		msg := goipp.NewRequest(goipp.DefaultVersion, op, 1)
		attr := func(name string, tag goipp.Tag, value string) goipp.Attribute {
			return goipp.MakeAttribute(name, tag, goipp.String(value))
		}
		msg.Operation.Add(attr("attributes-charset", goipp.TagCharset, "utf-8"))
		msg.Operation.Add(attr("attributes-natural-language", goipp.TagLanguage, "en"))
		msg.Operation.Add(attr("printer-uri", goipp.TagURI, "ipp://localhost/printers/"+p.Queue))
		msg.Operation.Add(attr("requesting-user-name", goipp.TagName, "root"))
		path := "/printers/" + p.Queue
		if op == goipp.OpCupsAddModifyPrinter {
			path = "/admin/"
			msg.Printer.Add(attr("device-uri", goipp.TagURI, p.deviceURI()))
			msg.Printer.Add(attr("ppd-name", goipp.TagName, p.Model))
			msg.Printer.Add(attr("auth-info-required", goipp.TagKeyword, "none"))
			msg.Printer.Add(goipp.MakeAttribute("printer-is-accepting-jobs", goipp.TagBoolean, goipp.Boolean(true)))
			msg.Printer.Add(goipp.MakeAttribute("printer-state", goipp.TagEnum, goipp.Integer(3)))
		}
		data, err := msg.EncodeBytes()
		if err != nil {
			return failure
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost"+path, bytes.NewReader(data))
		if err != nil {
			return failure
		}
		req.Header.Set("Content-Type", "application/ipp")
		req.Header.Set("Authorization", "PeerCred root")
		res, err := transport.RoundTrip(req)
		if err != nil {
			return failure
		}
		var result goipp.Message
		err = result.Decode(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if err != nil || res.StatusCode != 200 {
			return failure
		}
		status := goipp.Status(result.Code)
		if op == goipp.OpGetPrinterAttributes {
			if status < 0x100 {
				return errors.New("smb_exists")
			}
			if status != goipp.StatusErrorNotFound {
				return failure
			}
		} else if status >= 0x100 {
			return failure
		}
	}
	return nil
}
