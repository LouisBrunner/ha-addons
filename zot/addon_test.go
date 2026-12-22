package zot_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const registryPort = "5000"

type result struct {
	Registry    int
	Metrics     int
	SessionKeys bool
	Config      map[string]any
	Credentials map[string]any
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	got.Registry, _ = inst.Get(registryPort, "/v2/")
	got.Metrics, _ = inst.Get(registryPort, "/metrics")
	code, _ := inst.Exec("test", "-s", "/data/session-keys.json")
	got.SessionKeys = code == 0
	_, raw := inst.Exec("cat", "/etc/zot/config.json")
	got.Config = testhelpers.Parse(t, raw)
	code, raw = inst.Exec("cat", "/etc/zot/sync-credentials.json")
	if code == 0 {
		got.Credentials = testhelpers.Parse(t, raw)
	}
	return got
}

func TestRegistry(t *testing.T) {
	const options = `
external_url: https://zot.example.com
oidc:
  issuer: %s
  client_id: zot
  client_secret: %s
`
	const config = `
storage: {rootDirectory: /data/registry, gc: true, gcDelay: 1h, dedupe: true}
http:
  address: 0.0.0.0
  port: "5000"
  realm: zot
  externalUrl: https://zot.example.com
  compat: [docker2s2]
  readTimeout: 2m
  writeTimeout: 2m
  auth:
    openid:
      providers:
        oidc:
          name: ""
          clientid: zot
          clientsecret: %[2]s
          issuer: %[1]s
          scopes: [openid, profile, email, groups]
          claimMapping: {username: email, groups: groups}
    apiKey: true
    sessionKeysFile: /data/session-keys.json
  ratelimit: {rate: 100}
  accessControl:
    repositories:
      "**":
        policies:
          - {users: [], groups: [], actions: [read, create, update, delete]}
        defaultPolicy: []
        anonymousPolicy: []
    adminPolicy: {users: [], groups: [], actions: [read, create, update, delete]}
log: {level: info}
extensions:
  search: {enable: true, cve: {updateInterval: 24h}}
  ui: {enable: true}
`

	cases := []struct {
		name        string
		options     string
		wantFail    bool
		registry    int
		metrics     int
		patch       string
		credentials map[string]any
	}{
		{name: "defaults"},
		{
			name:     "anonymous read",
			options:  "anonymous_read: true",
			registry: http.StatusOK,
			patch:    `http: {accessControl: {repositories: {"**": {anonymousPolicy: [read]}}}}`,
		},
		{
			name:    "metrics behind login",
			options: "metrics_enabled: true",
			metrics: http.StatusUnauthorized,
			patch:   `extensions: {metrics: {enable: true}}`,
		},
		{
			name:    "blob upload timeout",
			options: "blob_upload_timeout: 5m",
			patch:   `http: {readTimeout: 5m, writeTimeout: 5m}`,
		},
		{
			name: "oidc identity mapping and admins",
			options: `
oidc:
  provider_name: Acme ID
  username_claim: preferred_username
  admin_identities:
    - alice
  admin_groups:
    - admins
`,
			patch: `
http:
  auth: {openid: {providers: {oidc: {name: Acme ID, claimMapping: {username: preferred_username}}}}}
  accessControl:
    repositories:
      "**":
        policies:
          - {users: [alice], groups: [admins], actions: [read, create, update, delete]}
    adminPolicy: {users: [alice], groups: [admins], actions: [read, create, update, delete]}
`,
		},
		{
			name: "global read only access",
			options: `
readonly_identities:
  - bob
readonly_groups:
  - viewers
`,
			patch: `
http:
  accessControl:
    repositories:
      "**":
        policies:
          - {users: [], groups: [], actions: [read, create, update, delete]}
          - {users: [bob], actions: [read]}
          - {groups: [viewers], actions: [read]}
`,
		},
		{
			name: "per repository overrides",
			options: `
repositories:
  - pattern: team/**
    readonly_identities:
      - ci
    readonly_groups:
      - viewers
  - pattern: public/**
    readonly_identities: []
    readonly_groups: []
    anonymous_read: true
`,
			registry: http.StatusOK,
			patch: `
http:
  accessControl:
    repositories:
      team/**:
        policies:
          - {users: [ci], actions: [read]}
          - {groups: [viewers], actions: [read]}
        defaultPolicy: []
        anonymousPolicy: []
      public/**:
        policies: []
        defaultPolicy: []
        anonymousPolicy: [read]
`,
		},
		{
			name: "storage tuning",
			options: `
storage:
  gc: false
  gc_delay: 2h
  dedupe: false
`,
			patch: `storage: {gc: false, gcDelay: 2h, dedupe: false}`,
		},
		{
			name: "retention policies",
			options: `
storage:
  retention:
    enabled: true
    delay: 12h
    policies:
      - repositories:
          - staging/**
        delete_untagged: true
        delete_referrers: true
        keep_tags:
          - patterns:
              - v.*
            most_recently_pushed_count: 10
          - patterns:
              - latest
            pulled_within: 48h
            pushed_within: 72h
`,
			patch: `
storage:
  retention:
    dryRun: false
    delay: 12h
    policies:
      - repositories: [staging/**]
        deleteReferrers: true
        deleteUntagged: true
        keepTags:
          - {patterns: [v.*], mostRecentlyPushedCount: 10}
          - {patterns: [latest], pulledWithin: 48h, pushedWithin: 72h}
`,
		},
		{
			name:    "vulnerability scan interval",
			options: "cve: {update_interval: 6h}",
			patch:   `extensions: {search: {cve: {updateInterval: 6h}}}`,
		},
		{
			name:    "vulnerability scan disabled",
			options: "cve: {enabled: false}",
			patch:   `extensions: {search: {cve: null}}`,
		},
		{
			name: "rate limit per method",
			options: `
rate_limit:
  requests_per_second: 50
  per_method:
    - method: GET
      requests_per_second: 10
`,
			patch: `http: {ratelimit: {rate: 50, methods: [{method: GET, rate: 10}]}}`,
		},
		{
			name:    "rate limit disabled",
			options: "rate_limit: {enabled: false}",
			patch:   `http: {ratelimit: null}`,
		},
		{
			name: "webhooks",
			options: `
webhooks:
  - url: https://example.com/hook
    username: someuser
    password: somepassword
  - url: https://example.com/hook2
    token: sometoken
`,
			patch: `
extensions:
  events:
    enable: true
    sinks:
      - {type: http, address: "https://example.com/hook", username: someuser, password: somepassword}
      - {type: http, address: "https://example.com/hook2", token: sometoken}
`,
		},
		{
			name: "annotation lint",
			options: `
lint:
  enabled: true
  mandatory_annotations:
    - org.opencontainers.image.source
`,
			patch: `extensions: {lint: {enable: true, mandatoryAnnotations: [org.opencontainers.image.source]}}`,
		},
		{
			name: "scrub",
			options: `
scrub:
  enabled: true
  interval: 3h
`,
			patch: `extensions: {scrub: {enable: true, interval: 3h}}`,
		},
		{
			name: "upstream sync",
			options: `
sync:
  - url: https://registry-1.docker.io
    on_demand: true
    username: puller
    password: pullersecret
  - url: https://ghcr.io
    poll_interval: 6h
    content_prefix: /myorg/**
    content_destination: /mirrored/myorg
`,
			patch: `
extensions:
  sync:
    enable: true
    credentialsFile: /etc/zot/sync-credentials.json
    registries:
      - {urls: ["https://registry-1.docker.io"], onDemand: true, tlsVerify: true}
      - urls: ["https://ghcr.io"]
        onDemand: false
        tlsVerify: true
        pollInterval: 6h
        content: [{prefix: /myorg/**, destination: /mirrored/myorg}]
`,
			credentials: map[string]any{"https://registry-1.docker.io": map[string]any{"username": "puller", "password": "pullersecret"}},
		},
		{name: "missing external url", options: `external_url: ""`, wantFail: true},
		{name: "missing issuer", options: `oidc: {issuer: ""}`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
		{name: "missing client secret", options: `oidc: {client_secret: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			oidc := testhelpers.NewOIDC(t)
			secret := testhelpers.Secret(t)
			base := fmt.Sprintf(options, oidc.Issuer(), secret)
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			want := result{
				Registry:    http.StatusUnauthorized,
				Metrics:     http.StatusNotFound,
				SessionKeys: true,
				Config:      testhelpers.Patch(t, fmt.Sprintf(config, oidc.Issuer(), secret), tc.patch),
				Credentials: tc.credentials,
			}
			if tc.registry != 0 {
				want.Registry = tc.registry
			}
			if tc.metrics != 0 {
				want.Metrics = tc.metrics
			}
			require.Equal(t, want, probe(t, addon.Run(t, base, tc.options)))
		})
	}
}
