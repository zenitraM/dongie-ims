// dongie-cgi is the CGI shim between uhttpd and dongie-ims's unix-socket JSON
// API. It replaces the python /www/cgi-bin/dongie shim on images without
// python, and adds LuCI session authentication so the API is reachable only
// from a logged-in LuCI session.
//
// uhttpd provides PATH_INFO (/v1/... or /meta), REQUEST_METHOD, QUERY_STRING,
// CONTENT_TYPE, CONTENT_LENGTH, HTTP_COOKIE and the request body on stdin. The
// shim speaks HTTP/1.0 over /run/dongie-ims/api.sock and answers with a CGI
// "Status:" header. Set DONGIE_CGI_NO_AUTH=1 to bypass the LuCI check (tests,
// non-LuCI setups, or a reverse proxy that authenticates on its own).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSocket = "/run/dongie-ims/api.sock"
	maxBody       = 12 << 20 // 12 MiB, same cap the python shim had
	maxResponse   = 64 << 20 // voicemail WAVs can be large; do not buffer forever
)

var errBodyTooLarge = errors.New("body too large")

// sessionValidator reports whether token names a live LuCI/rpcd session.
type sessionValidator func(token string) bool

type cgiRequest struct {
	path          string
	method        string
	query         string
	contentType   string
	contentLength int
	cookies       string
	sessionHeader string
	body          []byte
}

type cgiResponse struct {
	status      int
	contentType string
	body        []byte
}

func main() {
	req, err := requestFromEnv(os.Getenv, os.Stdin)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeCGI(os.Stdout, jsonResponse(status, err.Error()))
		return
	}
	noAuth := os.Getenv("DONGIE_CGI_NO_AUTH") == "1"
	resp := handle(req, net.Dial, ubusSessionValid, noAuth)
	writeCGI(os.Stdout, resp)
}

func requestFromEnv(getenv func(string) string, stdin io.Reader) (cgiRequest, error) {
	req := cgiRequest{
		path:          getenv("PATH_INFO"),
		method:        getenv("REQUEST_METHOD"),
		query:         getenv("QUERY_STRING"),
		contentType:   getenv("CONTENT_TYPE"),
		cookies:       getenv("HTTP_COOKIE"),
		sessionHeader: strings.TrimSpace(getenv("HTTP_X_LUCI_SESSION")),
	}
	if req.path == "" {
		req.path = "/v1/status"
	}
	if req.method == "" {
		req.method = http.MethodGet
	}
	if strings.ContainsAny(req.path+req.query+req.method+req.contentType, "\r\n") {
		return req, fmt.Errorf("invalid CGI environment")
	}
	if !validRequestTarget(req.path) || !validRequestTarget(req.query) {
		return req, fmt.Errorf("invalid request target")
	}
	if !validMethod(req.method) {
		return req, fmt.Errorf("invalid method")
	}

	n, err := strconv.Atoi(getenv("CONTENT_LENGTH"))
	if err != nil || n < 0 {
		n = 0
	}
	if n > maxBody {
		return req, errBodyTooLarge
	}
	req.contentLength = n
	if n > 0 {
		req.body = make([]byte, n)
		if _, err := io.ReadFull(stdin, req.body); err != nil {
			return req, fmt.Errorf("reading request body: %w", err)
		}
	}
	return req, nil
}

func validMethod(m string) bool {
	if m == "" {
		return false
	}
	for _, r := range m {
		if (r < 'A' || r > 'Z') && r != '-' {
			return false
		}
	}
	return true
}

// validRequestTarget rejects spaces and control bytes, so a decoded PATH_INFO
// or QUERY_STRING cannot change the upstream request line or headers.
func validRequestTarget(s string) bool {
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

// sessionToken returns the LuCI session token from the first cookie that is
// present, preferring the HTTPS-scoped cookie LuCI writes in both modes.
func sessionToken(cookieHeader string) string {
	if cookieHeader == "" {
		return ""
	}
	r := http.Request{Header: http.Header{"Cookie": []string{cookieHeader}}}
	values := make(map[string]string)
	for _, c := range r.Cookies() {
		if _, seen := values[c.Name]; !seen {
			values[c.Name] = c.Value
		}
	}
	for _, name := range []string{"sysauth_https", "sysauth_http", "sysauth", "dongie_sid"} {
		if v := values[name]; v != "" {
			return v
		}
	}
	return ""
}

// ubusSessionValid checks a LuCI token against rpcd's session manager. `ubus
// call session get` returns {"values":{"username":"root","token":"..."}} for a
// live authenticated session, an empty {"values":{}} for the unauthenticated
// zero session, and a non-zero exit status for unknown/expired tokens.
func ubusSessionValid(token string) bool {
	if token == "" || strings.Trim(token, "0") == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	payload, err := json.Marshal(map[string]string{"ubus_rpc_session": token})
	if err != nil {
		return false
	}
	ubusBin := "/bin/ubus"
	if _, err := os.Stat(ubusBin); err != nil {
		ubusBin = "ubus"
	}
	out, err := exec.CommandContext(ctx, ubusBin, "call", "session", "get", string(payload)).Output()
	if err != nil {
		return false
	}
	var res struct {
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.Values == nil {
		return false
	}
	user, _ := res.Values["username"].(string)
	return user != ""
}

func handle(req cgiRequest, dial func(string, string) (net.Conn, error), valid sessionValidator, noAuth bool) cgiResponse {
	if !noAuth {
		token := req.sessionHeader
		if token == "" {
			token = sessionToken(req.cookies)
		}
		if token == "" || valid == nil || !valid(token) {
			return jsonResponse(http.StatusUnauthorized, "authentication required")
		}
	}

	if req.path == "/meta" {
		hn, _ := os.Hostname()
		b, _ := json.Marshal(map[string]string{"hostname": hn})
		return cgiResponse{status: http.StatusOK, contentType: "application/json", body: b}
	}
	if !strings.HasPrefix(req.path, "/v1/") && req.path != "/v1" {
		return jsonResponse(http.StatusNotFound, "unknown path")
	}
	if len(req.body) > maxBody {
		return jsonResponse(http.StatusRequestEntityTooLarge, "body too large")
	}

	target := req.path
	if req.query != "" {
		target += "?" + req.query
	}
	return proxy(req, target, dial)
}

func proxy(req cgiRequest, target string, dial func(string, string) (net.Conn, error)) cgiResponse {
	c, err := dial("unix", defaultSocket)
	if err != nil {
		return jsonResponse(http.StatusBadGateway, "dongie api socket: "+err.Error())
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))

	var hdr strings.Builder
	fmt.Fprintf(&hdr, "%s %s HTTP/1.0\r\nHost: dongie-ims\r\nContent-Length: %d\r\n", req.method, target, len(req.body))
	if req.contentType != "" && len(req.body) > 0 {
		hdr.WriteString("Content-Type: " + req.contentType + "\r\n")
	}
	hdr.WriteString("\r\n")
	if _, err := io.WriteString(c, hdr.String()); err != nil {
		return jsonResponse(http.StatusBadGateway, "writing request: "+err.Error())
	}
	if len(req.body) > 0 {
		if _, err := c.Write(req.body); err != nil {
			return jsonResponse(http.StatusBadGateway, "writing request body: "+err.Error())
		}
	}

	// HTTP/1.0: the server closes the connection when the response is done.
	raw, err := io.ReadAll(io.LimitReader(c, maxResponse+1))
	if err != nil {
		return jsonResponse(http.StatusBadGateway, "reading response: "+err.Error())
	}
	if len(raw) > maxResponse {
		return jsonResponse(http.StatusBadGateway, "response too large")
	}
	i := strings.Index(string(raw), "\r\n\r\n")
	if i < 0 {
		return jsonResponse(http.StatusBadGateway, "malformed response from dongie api")
	}
	head, body := string(raw[:i]), raw[i+4:]

	status := http.StatusBadGateway
	contentType := "application/json"
	lines := strings.Split(head, "\r\n")
	if f := strings.Fields(lines[0]); len(f) >= 2 {
		if code, err := strconv.Atoi(f[1]); err == nil && code >= 100 && code <= 599 {
			status = code
		}
	}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "Content-Type") {
			if v = strings.TrimSpace(v); v != "" {
				contentType = v
			}
		}
	}
	if status == http.StatusBadGateway {
		return jsonResponse(status, "malformed response from dongie api")
	}
	return cgiResponse{status: status, contentType: contentType, body: body}
}

func jsonResponse(status int, msg string) cgiResponse {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return cgiResponse{status: status, contentType: "application/json", body: b}
}

func writeCGI(w io.Writer, resp cgiResponse) {
	ct := resp.contentType
	if ct == "" {
		ct = "application/json"
	}
	reason := http.StatusText(resp.status)
	if reason == "" {
		reason = "Status"
	}
	fmt.Fprintf(w, "Status: %d %s\r\nContent-Type: %s\r\nCache-Control: no-store\r\nContent-Length: %d\r\n\r\n", resp.status, reason, ct, len(resp.body))
	_, _ = w.Write(resp.body)
}
