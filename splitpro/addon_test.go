package splitpro_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const appPort = "3000"

type result struct {
	Status     int
	Providers  map[string]any
	SecretFile bool
	DatabaseUp bool
	Env        map[string]string
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	var body string
	got.Status, body = inst.Get(appPort, "/api/auth/providers")
	got.Providers = testhelpers.Parse(t, body)
	code, _ := inst.Exec("test", "-s", "/data/nextauth_secret")
	got.SecretFile = code == 0
	code, _ = inst.Exec("pg_isready", "-h", "127.0.0.1", "-d", "splitpro", "-U", "splitpro")
	got.DatabaseUp = code == 0
	got.Env = inst.Env("[n]ext-server")
	return got
}

func TestSplitPro(t *testing.T) {
	const baseline = `
external_url: https://splitpro.example.com
oidc:
  well_known_url: %s
  client_id: splitpro
  client_secret: %s
`
	const providers = `
oidc:
  id: oidc
  name: OIDC
  type: oauth
  signinUrl: https://splitpro.example.com/api/auth/signin/oidc
  callbackUrl: https://splitpro.example.com/api/auth/callback/oidc
`

	cases := []struct {
		name      string
		options   string
		wantFail  bool
		providers string
		env       map[string]string
	}{
		{name: "defaults"},
		{
			name:    "provider name",
			options: "oidc: {provider_name: Acme ID}",
			providers: `
oidc: null
acme id:
  id: acme id
  name: Acme ID
  type: oauth
  signinUrl: https://splitpro.example.com/api/auth/signin/acme id
  callbackUrl: https://splitpro.example.com/api/auth/callback/acme id
`,
			env: map[string]string{"OIDC_NAME": "Acme ID"},
		},
		{
			name: "landing page and uploads",
			options: `
default_homepage: /balances
upload_max_file_size_mb: 25
`,
			env: map[string]string{"DEFAULT_HOMEPAGE": "/balances", "UPLOAD_MAX_FILE_SIZE_MB": "25"},
		},
		{
			name: "cache cleanup",
			options: `
cache_cleanup:
  cron_rule: 0 3 * * 1
  retention_interval: 7 days
`,
			env: map[string]string{"CLEAR_CACHE_CRON_RULE": "0 3 * * 1", "CACHE_RETENTION_INTERVAL": "7 days"},
		},
		{name: "cache cleanup needs both settings", options: `cache_cleanup: {cron_rule: "0 3 * * 1"}`},
		{
			name:    "other external url",
			options: "external_url: https://split.example.org",
			providers: `
oidc:
  signinUrl: https://split.example.org/api/auth/signin/oidc
  callbackUrl: https://split.example.org/api/auth/callback/oidc
`,
			env: map[string]string{"NEXTAUTH_URL": "https://split.example.org"},
		},
		{name: "external url without scheme", options: "external_url: splitpro.example.com", wantFail: true},
		{name: "missing external url", options: `external_url: ""`, wantFail: true},
		{name: "missing well known url", options: `oidc: {well_known_url: ""}`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
		{name: "missing client secret", options: `oidc: {client_secret: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			oidc := testhelpers.NewOIDC(t)
			secret := testhelpers.Secret(t)
			base := fmt.Sprintf(baseline, oidc.WellKnownURL(), secret)
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			got := probe(t, addon.Run(t, base, tc.options))
			want := result{
				Status:     http.StatusOK,
				Providers:  testhelpers.Patch(t, providers, tc.providers),
				SecretFile: true,
				DatabaseUp: true,
				Env: testhelpers.Overlay(map[string]string{
					"NEXTAUTH_SECRET":         got.Env["NEXTAUTH_SECRET"],
					"NEXTAUTH_URL":            "https://splitpro.example.com",
					"NEXTAUTH_URL_INTERNAL":   "http://127.0.0.1:3000",
					"DATABASE_URL":            "postgresql://splitpro@127.0.0.1:5432/splitpro",
					"PORT":                    "3000",
					"HOSTNAME":                "0.0.0.0",
					"DISABLE_EMAIL_SIGNUP":    "true",
					"ENABLE_SENDING_INVITES":  "false",
					"INVITE_ONLY":             "false",
					"OIDC_CLIENT_ID":          "splitpro",
					"OIDC_CLIENT_SECRET":      secret,
					"OIDC_WELL_KNOWN_URL":     oidc.WellKnownURL(),
					"DEFAULT_HOMEPAGE":        "/home",
					"UPLOAD_MAX_FILE_SIZE_MB": "10",
				}, tc.env),
			}
			require.Equal(t, want, got)
		})
	}
}
