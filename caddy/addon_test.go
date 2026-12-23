package caddy_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const (
	httpPort  = "80"
	httpsPort = "443"
	site      = "app.example.com"
	megabyte  = 1 << 20
)

type result struct {
	Status int
	Header map[string]string
	Hits   int32
	Other  int32
}

func newUpstream(t *testing.T, hits *atomic.Int32) string {
	t.Helper()
	return testhelpers.HostServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("X-Powered-By", "upstream")
		_, err = fmt.Fprint(w, "hello from upstream")
		if err != nil {
			t.Errorf("upstream: %v", err)
		}
	}))
}

func TestCaddy(t *testing.T) {
	const baseline = `
base_domain: example.com
email: admin@example.com
local_certs: true
subdomains:
  - name: app
    upstream: {{ .Upstream }}
`
	secureOther := testhelpers.Request{Scheme: "https", Port: httpsPort, Host: "other.example.com", Path: "/"}
	secure := testhelpers.Request{Scheme: "https", Port: httpsPort, Host: site, Path: "/"}
	post := func(body string) testhelpers.Request {
		req := secure
		req.Method = http.MethodPost
		req.Body = body
		return req
	}

	cases := []struct {
		name    string
		options string
		request testhelpers.Request
		repeat  int
		headers []string
		want    result
	}{
		{
			name: "proxied with hardening headers",
			options: `
hardening:
  hsts:
    max_age_seconds: 1234
    include_subdomains: true
  permissions_policy:
    - camera
    - usb
`,
			request: secure,
			repeat:  1,
			headers: []string{"Strict-Transport-Security", "X-Frame-Options", "Permissions-Policy", "X-Powered-By", "Cache-Control"},
			want: result{Status: http.StatusOK, Hits: 1, Header: map[string]string{
				"Strict-Transport-Security": "max-age=1234; includeSubDomains",
				"X-Frame-Options":           "DENY",
				"Permissions-Policy":        "camera=(), usb=()",
			}},
		},
		{
			name: "several subdomains each with their own upstream",
			options: `
subdomains:
  - name: app
    upstream: {{ .Upstream }}
  - name: other
    upstream: {{ .Other }}
`,
			request: secureOther,
			repeat:  1,
			want:    result{Status: http.StatusOK, Other: 1},
		},
		{
			name: "no store and hsts disabled",
			options: `
subdomains:
  - name: app
    upstream: {{ .Upstream }}
    no_store: true
hardening:
  hsts:
    max_age_seconds: 0
`,
			request: secure,
			repeat:  1,
			headers: []string{"Strict-Transport-Security", "Cache-Control"},
			want:    result{Status: http.StatusOK, Hits: 1, Header: map[string]string{"Cache-Control": "no-store"}},
		},
		{
			name:    "plain http redirects to https",
			request: testhelpers.Request{Port: httpPort, Host: site, Path: "/"},
			repeat:  1,
			headers: []string{"Location"},
			want:    result{Status: http.StatusPermanentRedirect, Header: map[string]string{"Location": "https://" + site + "/"}},
		},
		{
			name: "scanner probes blocked",
			options: `
hardening:
  block_scanner_probes:
    - "*.secret"
`,
			request: testhelpers.Request{Scheme: "https", Port: httpsPort, Host: site, Path: "/leak.secret"},
			repeat:  1,
			want:    result{Status: http.StatusForbidden},
		},
		{
			name: "rate limit",
			options: `
hardening:
  rate_limit:
    events: 3
    window: 1m
`,
			request: secure,
			repeat:  4,
			want:    result{Status: http.StatusTooManyRequests, Hits: 3},
		},
		{
			name:    "body above limit",
			options: "max_body_size_megabytes: 1",
			request: post(strings.Repeat("x", 2*megabyte)),
			repeat:  1,
			want:    result{Status: http.StatusRequestEntityTooLarge},
		},
		{
			name:    "body within limit",
			options: "max_body_size_megabytes: 1",
			request: post("small"),
			repeat:  1,
			want:    result{Status: http.StatusOK, Hits: 1},
		},
		{
			name: "subdomain overrides body limit",
			options: `
max_body_size_megabytes: 1
subdomains:
  - name: app
    upstream: {{ .Upstream }}
    max_body_size_megabytes: 0
`,
			request: post(strings.Repeat("x", 2*megabyte)),
			repeat:  1,
			want:    result{Status: http.StatusOK, Hits: 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addon := testhelpers.New(t)
			var hits, other atomic.Int32
			data := struct{ Upstream, Other string }{newUpstream(t, &hits), newUpstream(t, &other)}
			inst := addon.Run(t, testhelpers.Render(t, baseline, data), testhelpers.Render(t, tc.options, data))

			var got result
			var headers http.Header
			for range tc.repeat {
				got.Status, headers, _ = inst.Do(tc.request)
			}
			for _, name := range tc.headers {
				value := headers.Get(name)
				if value == "" {
					continue
				}
				if got.Header == nil {
					got.Header = map[string]string{}
				}
				got.Header[name] = value
			}
			got.Hits = hits.Load()
			got.Other = other.Load()
			require.Equal(t, tc.want, got)
		})
	}
}

func TestCaddySnippets(t *testing.T) {
	const options = `
base_domain: example.com
email: admin@example.com
local_certs: true
subdomains:
  - name: app
    upstream: {{ .Upstream }}
`
	type result struct {
		Status int
		Added  string
		Body   string
		Stored bool
	}
	get := func(host, path string) testhelpers.Request {
		return testhelpers.Request{Scheme: "https", Port: httpsPort, Host: host, Path: path}
	}

	cases := []struct {
		name    string
		files   map[string]string
		request testhelpers.Request
		want    result
	}{
		{
			name:    "global options",
			files:   map[string]string{"/config/global.d/a.caddy": "storage file_system /tmp/storage\n"},
			request: get(site, "/"),
			want:    result{Status: http.StatusOK, Body: "hello from upstream", Stored: true},
		},
		{
			name:    "probe matcher",
			files:   map[string]string{"/config/probes.d/a.caddy": "method POST\n"},
			request: get(site, "/leak.env"),
			want:    result{Status: http.StatusOK, Body: "hello from upstream"},
		},
		{
			name:    "site of its subdomain",
			files:   map[string]string{"/config/sites.d/app/a.caddy": "header X-Added yes\n"},
			request: get(site, "/"),
			want:    result{Status: http.StatusOK, Added: "yes", Body: "hello from upstream"},
		},
		{
			name:    "site of another subdomain",
			files:   map[string]string{"/config/sites.d/other/a.caddy": "header X-Added yes\n"},
			request: get(site, "/"),
			want:    result{Status: http.StatusOK, Body: "hello from upstream"},
		},
		{
			name:    "extra site",
			files:   map[string]string{"/config/extra.d/a.caddy": "extra.example.com {\n\trespond extra\n}\n"},
			request: get("extra.example.com", "/"),
			want:    result{Status: http.StatusOK, Body: "extra"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			data := struct{ Upstream string }{newUpstream(t, &hits)}
			inst := testhelpers.New(t).WithFiles(tc.files).Run(t, testhelpers.Render(t, options, data))

			status, headers, body := inst.Do(tc.request)
			stored, _ := inst.Exec("test", "-d", "/tmp/storage")
			require.Equal(t, tc.want, result{Status: status, Added: headers.Get("X-Added"), Body: body, Stored: stored == 0})
		})
	}
}

func TestCaddyPersistence(t *testing.T) {
	const options = `
base_domain: example.com
email: admin@example.com
local_certs: true
subdomains:
  - name: app
    upstream: app.internal:8080
`
	inst := testhelpers.New(t).Run(t, options)

	require.Eventually(t, func() bool {
		status, _ := inst.Exec("test", "-d", "/data/caddy/certificates/local/app.example.com")
		return status == 0
	}, 10*time.Second, 100*time.Millisecond)
}

func TestCaddyConfig(t *testing.T) {
	const options = `
base_domain: example.com
email: admin@example.com
local_certs: true
subdomains:
{{- range .Sites }}
  - name: {{ .Name }}
    upstream: {{ .Upstream }}
{{- end }}
`
	const adapted = `
admin: {disabled: true}
apps:
  http:
    servers:
      srv0:
        client_ip_headers: [Cf-Connecting-Ip]
        idle_timeout: 60000000000
        listen: [":443"]
        logs:
          logger_names:
{{- range .Sites }}
            {{ .Name }}.example.com: [""]
{{- end }}
        read_header_timeout: 60000000000
        read_timeout: 300000000000
        routes:
{{- range .Sites }}
          - handle:
              - handler: subroute
                routes:
                  - handle:
                      - handler: headers
                        response:
                          add: {Content-Security-Policy: ["frame-ancestors 'none'"]}
                          deferred: true
                          delete: [X-Powered-By]
                          set:
                            Cross-Origin-Embedder-Policy: [credentialless]
                            Cross-Origin-Opener-Policy: [same-origin]
                            Permissions-Policy:
                              - "browsing-topics=(), attribution-reporting=(), local-fonts=(), idle-detection=(), ch-ua-high-entropy-values=(), compute-pressure=(), camera=(), microphone=(), geolocation=(), usb=(), hid=(), serial=(), bluetooth=(), midi=(), display-capture=(), payment=(), fullscreen=(), autoplay=(), picture-in-picture=(), screen-wake-lock=(), window-management=(), clipboard-read=()"
                            Referrer-Policy: [same-origin]
                            Strict-Transport-Security: ["max-age=63072000; includeSubDomains"]
                            X-Content-Type-Options: [nosniff]
                            X-Frame-Options: [DENY]
                      - handler: request_body
                        max_size: 16000000
                      - handler: rate_limit
                        rate_limits:
                          {{ .Name }}_limit: {key: "{http.vars.client_ip}", max_events: 500, window: 10000000000}
                  - handle: [{handler: static_response, status_code: 403}]
                    match:
                      - path: ["*..*", "*.env", "*.env/*", "*.git/*", "*config.php*", "*wp-config*"]
                  - handle:
                      - handler: reverse_proxy
                        upstreams: [{dial: "{{ .Upstream }}"}]
            match: [{host: ["{{ .Name }}.example.com"]}]
            terminal: true
{{- end }}
        trusted_proxies: {ranges: ["172.30.33.0/24"], source: static}
        write_timeout: 300000000000
      srv1:
        client_ip_headers: [Cf-Connecting-Ip]
        idle_timeout: 60000000000
        listen: [":8080"]
        read_header_timeout: 60000000000
        read_timeout: 300000000000
        routes:
          - handle:
              - handler: subroute
                routes:
                  - handle: [{handler: static_response, status_code: 200}]
            match: [{path: [/healthz]}]
          - handle: [{handler: static_response, status_code: 421}]
        trusted_proxies: {ranges: ["172.30.33.0/24"], source: static}
        write_timeout: 300000000000
  tls:
    automation:
      policies:
        - issuers: [{module: internal}]
`
	type site struct{ Name, Upstream string }
	app := site{"app", "app.internal:8080"}
	other := site{"other", "other.internal:9090"}

	cases := []struct {
		name  string
		sites []site
		order []site
	}{
		{name: "defaults", sites: []site{app}, order: []site{app}},
		{name: "several subdomains", sites: []site{app, other}, order: []site{other, app}},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data := struct{ Sites []site }{tc.sites}
			opts := testhelpers.Render(t, options, data)
			inst := addon.Run(t, opts)
			_, raw := inst.Exec("caddy", "adapt", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile")
			want := testhelpers.Parse(t, testhelpers.Render(t, adapted, struct{ Sites []site }{tc.order}))
			require.Equal(t, want, testhelpers.Parse(t, raw))
		})
	}
}
