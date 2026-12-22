package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSMBFieldsAndEscaping(t *testing.T) {
	p := smbPrinter{Server: "192.0.2.50", Share: "Printer #1", Domain: "WINPC", Username: "print user", Password: "a@:/%+"}
	if !p.valid() || p.deviceURI() != "smb://print%20user:a%40%3A%2F%25%2B@WINPC/192.0.2.50/Printer%20%231" {
		t.Fatal("incorrect SMB URI encoding")
	}
	p.Domain = ""
	if !strings.Contains(p.deviceURI(), "@192.0.2.50/") {
		t.Fatal("unexpected domain")
	}
	for _, field := range []*string{&p.Server, &p.Share, &p.Domain, &p.Username, &p.Password} {
		original := *field
		*field = "value\npassword = injected"
		if p.valid() {
			t.Error("accepted multiline field")
		}
		*field = original
	}
	for _, host := range []string{"", "-U", "host:445", "user@host", "host/share", "host\\share", "smb://host", ".."} {
		if validSMBHost(host) {
			t.Errorf("accepted %q", host)
		}
	}
	for _, m := range []string{"everywhere", "__raw__", "raw", "", "../test"} {
		if validSMBModel(m) {
			t.Errorf("accepted %q", m)
		}
	}
}

func TestSMBTestUsesStdinAndRedactsErrors(t *testing.T) {
	dir := t.TempDir()
	writeFakeTool(t, filepath.Join(dir, "smbclient"), `
case "$*" in *fixture-secret*) exit 1;; esac
IFS= read -r user
IFS= read -r password
echo "$password" >&2
[ "$user" = "username = print" ] && [ "$password" = "password = fixture-secret" ]
`)
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		password string
		want     int
	}{{"fixture-secret", 200}, {"fixture-secret-wrong", 422}, {"fixture-secret\n", 400}} {
		data, _ := json.Marshal(smbPrinter{Server: "host", Share: "Printer", Username: "print", Password: tc.password})
		w := httptest.NewRecorder()
		smbTestHandler(w, httptest.NewRequest("POST", "/", strings.NewReader(string(data))))
		if w.Code != tc.want || strings.Contains(w.Body.String(), "fixture-secret") {
			t.Errorf("unexpected status or credentials disclosed (%d)", w.Code)
		}
	}
}
