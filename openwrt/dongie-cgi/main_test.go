package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSessionToken(t *testing.T) {
	tests := []struct {
		name   string
		cookie string
		want   string
	}{
		{"empty", "", ""},
		{"https", "sysauth_https=abc123", "abc123"},
		{"http fallback", "sysauth_http=http-token", "http-token"},
		{"legacy", "sysauth=legacy-token", "legacy-token"},
		{"precedence", "sysauth=legacy; sysauth_http=http; sysauth_https=https", "https"},
		{"unrelated", "foo=bar; baz=qux", ""},
		{"empty https then http", "sysauth_https=; sysauth_http=http", "http"},
		{"quoted", `sysauth_https="quoted-token"`, "quoted-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sessionToken(tt.cookie); got != tt.want {
				t.Fatalf("sessionToken(%q) = %q, want %q", tt.cookie, got, tt.want)
			}
		})
	}
}

func TestAuthGating(t *testing.T) {
	sawToken := ""
	valid := func(token string) bool {
		sawToken = token
		return token == "good"
	}
	noDial := func(string, string) (net.Conn, error) {
		t.Fatal("dial must not run when authentication fails")
		return nil, nil
	}
	badDial := func(string, string) (net.Conn, error) {
		return nil, os.ErrNotExist
	}

	req := cgiRequest{path: "/v1/status", method: "GET"}
	tests := []struct {
		name   string
		cookie string
		noAuth bool
		want   int
	}{
		{"no cookie", "", false, 401},
		{"invalid cookie", "sysauth_https=bad", false, 401},
		{"valid cookie", "sysauth_https=good", false, 502},
		{"opt out", "", true, 502},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sawToken = ""
			r := req
			r.cookies = tt.cookie
			dial := noDial
			if tt.want != 401 {
				dial = badDial
			}
			resp := handle(r, dial, valid, tt.noAuth)
			if resp.status != tt.want {
				t.Fatalf("status = %d, want %d", resp.status, tt.want)
			}
			if tt.want == 401 && !bytes.Contains(resp.body, []byte("authentication required")) {
				t.Fatalf("401 body = %s", resp.body)
			}
			if !tt.noAuth && tt.cookie != "" && sawToken != "good" && strings.Contains(tt.cookie, "good") {
				t.Fatalf("validator saw %q, want good", sawToken)
			}
		})
	}
}

func TestMeta(t *testing.T) {
	req := cgiRequest{path: "/meta", method: "GET", cookies: "sysauth_https=good"}
	resp := handle(req, nil, func(string) bool { return true }, false)
	if resp.status != 200 {
		t.Fatalf("status = %d", resp.status)
	}
	if resp.contentType != "application/json" {
		t.Fatalf("content type = %q", resp.contentType)
	}
	host, _ := os.Hostname()
	if !bytes.Contains(resp.body, []byte(host)) {
		t.Fatalf("body = %s, want hostname %q", resp.body, host)
	}
}

func TestMetaAuthRequired(t *testing.T) {
	resp := handle(cgiRequest{path: "/meta", method: "GET"}, nil, func(string) bool { return true }, false)
	if resp.status != 401 {
		t.Fatalf("status = %d, want 401", resp.status)
	}
}

func TestProxyForwarding(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	got := make(chan string, 1)
	go func() {
		br := bufio.NewReader(server)
		line, err := br.ReadString('\n')
		if err != nil {
			got <- "request line: " + err.Error()
			return
		}
		headers := map[string]string{}
		for {
			l, err := br.ReadString('\n')
			if err != nil {
				got <- "headers: " + err.Error()
				return
			}
			l = strings.TrimRight(l, "\r\n")
			if l == "" {
				break
			}
			k, v, _ := strings.Cut(l, ":")
			headers[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
		n, _ := strconv.Atoi(headers["content-length"])
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			got <- "body: " + err.Error()
			return
		}
		got <- strings.TrimSpace(line) + "\n" + headers["content-type"] + "\n" + string(body)
		_, _ = io.WriteString(server, "HTTP/1.0 200 OK\r\nContent-Type: audio/wav\r\nX-Ignored: yes\r\n\r\nRIFFpayload")
		_ = server.Close()
	}()

	req := cgiRequest{
		path:        "/v1/calls/7/dtmf",
		query:       "after=3&x=%20",
		method:      "POST",
		contentType: "application/json",
		body:        []byte(`{"digits":"123#"}`),
		cookies:     "sysauth_https=good",
	}
	resp := handle(req, func(network, addr string) (net.Conn, error) {
		if network != "unix" || addr != defaultSocket {
			t.Fatalf("dial(%q, %q)", network, addr)
		}
		return client, nil
	}, func(token string) bool { return token == "good" }, false)

	if resp.status != 200 {
		t.Fatalf("status = %d, body = %s", resp.status, resp.body)
	}
	if resp.contentType != "audio/wav" {
		t.Fatalf("content type = %q, want audio/wav", resp.contentType)
	}
	if string(resp.body) != "RIFFpayload" {
		t.Fatalf("body = %q", resp.body)
	}

	select {
	case s := <-got:
		want := "POST /v1/calls/7/dtmf?after=3&x=%20 HTTP/1.0\napplication/json\n{\"digits\":\"123#\"}"
		if s != want {
			t.Fatalf("upstream saw:\n%s\nwant:\n%s", s, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upstream did not receive the request")
	}
}

func TestProxyDefaultsContentType(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	go func() {
		br := bufio.NewReader(server)
		for {
			l, err := br.ReadString('\n')
			if err != nil || l == "\r\n" {
				break
			}
		}
		_, _ = io.WriteString(server, "HTTP/1.0 200 OK\r\n\r\n{}")
		_ = server.Close()
	}()

	resp := handle(cgiRequest{path: "/v1/status", method: "GET"}, func(string, string) (net.Conn, error) {
		return client, nil
	}, func(string) bool { return true }, true)
	if resp.status != 200 || resp.contentType != "application/json" || string(resp.body) != "{}" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestUnknownPath(t *testing.T) {
	resp := handle(cgiRequest{path: "/nope", method: "GET"}, nil, nil, true)
	if resp.status != 404 {
		t.Fatalf("status = %d, want 404", resp.status)
	}
}

func TestRequestBodyCap(t *testing.T) {
	getenv := func(k string) string {
		switch k {
		case "PATH_INFO":
			return "/v1/dial"
		case "REQUEST_METHOD":
			return "POST"
		case "CONTENT_LENGTH":
			return strconv.Itoa(maxBody + 1)
		}
		return ""
	}
	if _, err := requestFromEnv(getenv, strings.NewReader("")); err == nil {
		t.Fatal("expected an error for an oversized body")
	}
}

func TestCRLFRejected(t *testing.T) {
	getenv := func(k string) string {
		if k == "PATH_INFO" {
			return "/v1/status\r\nX-Evil: 1"
		}
		return ""
	}
	if _, err := requestFromEnv(getenv, strings.NewReader("")); err == nil {
		t.Fatal("expected an error for CRLF in PATH_INFO")
	}
}
