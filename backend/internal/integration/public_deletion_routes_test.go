package integration

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The rehearsal has three distinct internal listeners and no host ports.
func TestPublicDeletionRoutes(t *testing.T) {
	if os.Getenv("ASOS_PUBLIC_DELETION") != "1" {
		t.Skip("requires the isolated public deletion gateway")
	}
	client := &http.Client{Transport: &http.Transport{}, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	const origin = "http://proxy:8083"
	request := func(method, address string, status int) ([]byte, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil || resp.StatusCode != status || resp.Header.Get("Set-Cookie") != "" {
			t.Fatalf("%s %s: unexpected response (status %d)", method, address, resp.StatusCode)
		}
		if strings.HasPrefix(address, origin) && (resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Referrer-Policy") != "no-referrer" || resp.Header.Get("X-Content-Type-Options") != "nosniff") {
			t.Fatalf("missing public origin protections on %s", address)
		}
		return data, resp.Header
	}
	for _, path := range []string{"/", "/index.html", "/assets/", "/assets/index.js", "/account-deletion.html", "/account-deletion?demo=1", "/healthz", "/readyz", "/api/readyz", "/api/v1/config", "/api/v1/admin", "/api/v1/admin/me", "/api/v1/cases", "/api/v1/me", "/api/v1/search", "/api/v1/message/demo", "/privacy.txt", "/deletion-help.txt"} {
		request("GET", origin+path, 404)
	}
	for _, path := range []string{"/api/v1/account-deletion/email/challenge", "/api/v1/account-deletion/request"} {
		request("GET", origin+path, 404)
		request("PUT", origin+path, 404)
		request("POST", origin+path+"/", 404)
	}
	for _, path := range []string{"/account-deletion", "/api/v1/admin/auth/login", "/api/v1/auth/email/challenge"} {
		request("POST", origin+path, 404)
	}
	for _, path := range []string{"/", "/readyz", "/account-deletion", "/privacy", "/deletion-help", "/api/v1/admin", "/api/v1/admin/me"} {
		request("GET", "http://proxy:8081"+path, 404)
	}
	request("GET", "http://proxy:8081/api/v1/config", 200)
	request("GET", "http://proxy:8082/account-deletion", 200)
	for _, path := range []string{"/privacy", "/deletion-help"} {
		data, h := request("GET", origin+path, 200)
		if !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || strings.TrimSpace(string(data)) != "DEMO "+path {
			t.Fatalf("unexpected public document at %s", path)
		}
	}
	page, h := request("GET", origin+"/account-deletion", 200)
	if !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") || !bytes.Contains(page, []byte("Delete your account")) {
		t.Fatal("missing protected deletion entry")
	}
	asset := regexp.MustCompile(`(?:href|src)="(/assets/account-deletion-[A-Za-z0-9_-]{8}[.](?:js|css))"`)
	links := asset.FindAllSubmatch(page, -1)
	if len(links) != 2 || bytes.Count(page, []byte("/assets/")) != 2 {
		t.Fatal("expected only the deletion script and stylesheet")
	}
	var js, css bool
	for _, link := range links {
		p := string(link[1])
		content, h := request("GET", origin+p, 200)
		request("GET", origin+p+".map", 404)
		if strings.HasSuffix(p, ".js") {
			js = strings.Contains(h.Get("Content-Type"), "javascript") && bytes.Contains(content, []byte("/deletion-help")) && bytes.Contains(content, []byte("/privacy")) && !bytes.Contains(content, []byte("/api/v1/admin"))
		} else {
			css = strings.HasPrefix(h.Get("Content-Type"), "text/css") && len(content) > 0
		}
	}
	if !js || !css {
		t.Fatal("missing dedicated public assets or escalation links")
	}
}
