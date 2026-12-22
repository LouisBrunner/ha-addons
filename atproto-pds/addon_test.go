package atprotopds_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const (
	appPort  = "3000"
	hostname = "pds.example.com"
)

type result struct {
	Description   map[string]any
	Gatekeeper    bool
	Secrets       bool
	UnknownHost   int
	ManagePage    int
	PDSEnv        map[string]string
	GatekeeperEnv map[string]string
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	status, _, body := inst.GetHost(appPort, hostname, "/xrpc/com.atproto.server.describeServer")
	require.Equal(t, http.StatusOK, status, body)
	got.Description = testhelpers.Parse(t, body)
	code, _ := inst.Exec("nc", "-z", "127.0.0.1", "3002")
	got.Gatekeeper = code == 0
	code, _ = inst.Exec("test", "-s", "/data/secrets.env")
	got.Secrets = code == 0
	got.UnknownHost, _, _ = inst.GetHost(appPort, "other.example.com", "/xrpc/_health")
	got.ManagePage, _, _ = inst.GetHost(appPort, hostname, "/account/manage")
	got.PDSEnv = inst.Env("[n]ode.*pds/index.ts")
	if got.Gatekeeper {
		got.GatekeeperEnv = inst.Env("[p]ds_gatekeeper")
	}
	return got
}

func TestPDS(t *testing.T) {
	const baseline = `
hostname: %s
admin_password: %s
smtp_url: smtp://user:pass@mail.example.com:587
contact_email: admin@example.com
`
	const description = `
did: did:web:pds.example.com
availableUserDomains: [.pds.example.com]
inviteCodeRequired: true
links: {}
phoneVerificationRequired: false
contact: {email: admin@example.com}
`

	cases := []struct {
		name         string
		options      string
		wantFail     bool
		description  string
		manage       int
		noGatekeeper bool
		pdsEnv       map[string]string
		gatekeeper   map[string]string
	}{
		{name: "invites required by default"},
		{
			name: "open registration with custom domains and links",
			options: `
invite_required: false
service_handle_domains:
  - .example.com
  - .example.org
privacy_policy_url: https://example.com/privacy
terms_of_service_url: https://example.com/terms
`,
			description: `
availableUserDomains: [.example.com, .example.org]
inviteCodeRequired: false
links: {privacyPolicy: "https://example.com/privacy", termsOfService: "https://example.com/terms"}
`,
			pdsEnv: map[string]string{
				"PDS_INVITE_REQUIRED":        "false",
				"PDS_SERVICE_HANDLE_DOMAINS": ".example.com,.example.org",
				"PDS_PRIVACY_POLICY_URL":     "https://example.com/privacy",
				"PDS_TERMS_OF_SERVICE_URL":   "https://example.com/terms",
			},
		},
		{
			name: "mail sender and contact",
			options: `
smtp_from: pds@example.org
contact_email: ops@example.org
`,
			description: `contact: {email: ops@example.org}`,
			pdsEnv:      map[string]string{"PDS_CONTACT_EMAIL_ADDRESS": "ops@example.org", "PDS_EMAIL_FROM_ADDRESS": "pds@example.org"},
			gatekeeper:  map[string]string{"PDS_EMAIL_FROM_ADDRESS": "pds@example.org"},
		},
		{
			name: "network endpoints",
			options: `
relays:
  - https://relay.example.com
  - https://relay.example.org
blob_upload_limit_megabytes: 10
plc_url: https://plc.example.com
app_view:
  url: https://appview.example.com
  did: did:web:appview.example.com
report_service:
  url: https://mod.example.com
  did: did:plc:abcdefghijklmnopqrstuvwx
`,
			pdsEnv: map[string]string{
				"PDS_CRAWLERS":           "https://relay.example.com,https://relay.example.org",
				"PDS_BLOB_UPLOAD_LIMIT":  "10485760",
				"PDS_DID_PLC_URL":        "https://plc.example.com",
				"PDS_BSKY_APP_VIEW_URL":  "https://appview.example.com",
				"PDS_BSKY_APP_VIEW_DID":  "did:web:appview.example.com",
				"PDS_REPORT_SERVICE_URL": "https://mod.example.com",
				"PDS_REPORT_SERVICE_DID": "did:plc:abcdefghijklmnopqrstuvwx",
			},
		},
		{
			name: "rate limits bypass",
			options: `
rate_limits:
  bypass_key: e2e-bypass-5d1c0f93a7b24e86
  bypass_ips:
    - 10.0.0.1
    - 2001:db8::1
`,
			pdsEnv: map[string]string{"PDS_RATE_LIMIT_BYPASS_KEY": "e2e-bypass-5d1c0f93a7b24e86", "PDS_RATE_LIMIT_BYPASS_IPS": "10.0.0.1,2001:db8::1"},
		},
		{name: "rate limits disabled", options: "rate_limits: {enabled: false}", pdsEnv: map[string]string{"PDS_RATE_LIMITS_ENABLED": "false"}},
		{
			name: "repo imports",
			options: `
repo_imports:
  enabled: true
  max_size_megabytes: 50
`,
			pdsEnv: map[string]string{"PDS_ACCEPTING_REPO_IMPORTS": "true", "PDS_MAX_REPO_IMPORT_SIZE": "52428800"},
		},
		{
			name: "oauth trusted clients",
			options: `
oauth_trusted_clients:
  - https://client.example.com/metadata.json
`,
			pdsEnv: map[string]string{"PDS_OAUTH_TRUSTED_CLIENTS": "https://client.example.com/metadata.json"},
		},
		{
			name:    "recovery key",
			options: "recovery_did_key: did:key:zQ3shokFTS3brHcDQrn82RUDfCZESWL1ZdCEJwekUDPQiYBme",
			pdsEnv:  map[string]string{"PDS_RECOVERY_DID_KEY": "did:key:zQ3shokFTS3brHcDQrn82RUDfCZESWL1ZdCEJwekUDPQiYBme"},
		},
		{name: "password login", options: "password_login: true", pdsEnv: map[string]string{"PDS_EXT_PASSWORD_LOGIN": "true"}},
		{
			name:    "management page",
			options: "extra_management_page: true",
			manage:  http.StatusOK,
			pdsEnv:  map[string]string{"PDS_EXT_MANAGEMENT_PAGE": "true"},
		},
		{name: "gatekeeper disabled", options: "gatekeeper: {enabled: false}", noGatekeeper: true, description: `phoneVerificationRequired: null`},
		{
			name:       "gatekeeper migrations only",
			options:    "gatekeeper: {only_migrations: true}",
			gatekeeper: map[string]string{"GATEKEEPER_ALLOW_ONLY_MIGRATIONS": "true"},
		},
		{
			name: "gatekeeper captcha",
			options: `
gatekeeper:
  captcha:
    enabled: true
    hcaptcha_site_key: e2e-site-key
    hcaptcha_secret_key: e2e-secret-key-8c41d6f2
`,
			description: `phoneVerificationRequired: true`,
			gatekeeper: map[string]string{
				"GATEKEEPER_CREATE_ACCOUNT_CAPTCHA":    "true",
				"PDS_HCAPTCHA_SITE_KEY":                "e2e-site-key",
				"PDS_HCAPTCHA_SECRET_KEY":              "e2e-secret-key-8c41d6f2",
				"GATEKEEPER_DEFAULT_CAPTCHA_REDIRECT":  "https://" + hostname,
				"GATEKEEPER_CAPTCHA_SUCCESS_REDIRECTS": "https://" + hostname,
			},
		},
		{name: "missing hostname", options: `hostname: ""`, wantFail: true},
		{name: "missing admin password", options: `admin_password: ""`, wantFail: true},
		{name: "missing smtp url", options: `smtp_url: ""`, wantFail: true},
		{name: "missing contact email", options: `contact_email: ""`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			password := testhelpers.Secret(t)
			base := fmt.Sprintf(baseline, hostname, password)
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			got := probe(t, addon.Run(t, base, tc.options))
			want := result{
				Description: testhelpers.Patch(t, description, tc.description),
				Gatekeeper:  !tc.noGatekeeper,
				Secrets:     true,
				UnknownHost: http.StatusMisdirectedRequest,
				ManagePage:  http.StatusNotFound,
				PDSEnv: testhelpers.Overlay(map[string]string{
					"PDS_JWT_SECRET": got.PDSEnv["PDS_JWT_SECRET"],
					"PDS_PLC_ROTATION_KEY_K256_PRIVATE_KEY_HEX": got.PDSEnv["PDS_PLC_ROTATION_KEY_K256_PRIVATE_KEY_HEX"],
					"PDS_HOSTNAME":                hostname,
					"PDS_PUBLIC_URL":              "https://" + hostname,
					"PDS_ADMIN_PASSWORD":          password,
					"PDS_EMAIL_SMTP_URL":          "smtp://user:pass@mail.example.com:587",
					"PDS_EMAIL_FROM_ADDRESS":      "no-reply@" + hostname,
					"PDS_CONTACT_EMAIL_ADDRESS":   "admin@example.com",
					"PDS_INVITE_REQUIRED":         "true",
					"PDS_CRAWLERS":                "https://bsky.network",
					"PDS_BLOB_UPLOAD_LIMIT":       "104857600",
					"PDS_DID_PLC_URL":             "https://plc.directory",
					"PDS_BSKY_APP_VIEW_URL":       "https://api.bsky.app",
					"PDS_BSKY_APP_VIEW_DID":       "did:web:api.bsky.app",
					"PDS_REPORT_SERVICE_URL":      "https://mod.bsky.app",
					"PDS_REPORT_SERVICE_DID":      "did:plc:ar7c4by46qjdydhdevvrndac",
					"PDS_RATE_LIMITS_ENABLED":     "true",
					"PDS_ACCEPTING_REPO_IMPORTS":  "false",
					"PDS_EXT_PASSWORD_LOGIN":      "false",
					"PDS_EXT_MANAGEMENT_PAGE":     "false",
					"PDS_PORT":                    "3001",
					"PDS_DATA_DIRECTORY":          "/data/pds",
					"PDS_BLOBSTORE_DISK_LOCATION": "/data/blobs",
					"LOG_ENABLED":                 "true",
				}, tc.pdsEnv),
			}
			if tc.manage != 0 {
				want.ManagePage = tc.manage
			}
			if want.Gatekeeper {
				want.GatekeeperEnv = testhelpers.Overlay(map[string]string{
					"GATEKEEPER_JWE_KEY":                  got.GatekeeperEnv["GATEKEEPER_JWE_KEY"],
					"GATEKEEPER_HOST":                     "127.0.0.1",
					"GATEKEEPER_PORT":                     "3002",
					"GATEKEEPER_REQUEST_LOGGING":          "true",
					"GATEKEEPER_TWO_FACTOR_EMAIL_SUBJECT": "Sign in to " + hostname,
					"PDS_BASE_URL":                        "http://127.0.0.1:3001",
					"PDS_HOSTNAME":                        hostname,
					"PDS_PUBLIC_URL":                      "https://" + hostname,
					"PDS_EMAIL_SMTP_URL":                  "smtp://user:pass@mail.example.com:587",
					"PDS_EMAIL_FROM_ADDRESS":              "no-reply@" + hostname,
					"PDS_DATA_DIRECTORY":                  "/data/pds",
				}, tc.gatekeeper)
			}
			require.Equal(t, want, got)
		})
	}
}
