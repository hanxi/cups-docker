//go:build !cups_agent

package main

import (
	"net"
	"testing"
)

func TestListenHTTPIPv4Wildcard(t *testing.T) {
	listener, err := listenHTTP("0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	addr := listener.Addr().(*net.TCPAddr)
	if !addr.IP.Equal(net.IPv4zero) {
		t.Fatalf("listening on %s, want IPv4 wildcard", addr)
	}
}
