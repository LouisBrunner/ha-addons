package fusion_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const appPort = "8080"

type result struct {
	OIDCEnabled  int
	PasswordFile bool
	Env          map[string]string
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	got.OIDCEnabled, _ = inst.Get(appPort, "/api/oidc/enabled")
	code, _ := inst.Exec("test", "-s", "/data/fusion_password")
	got.PasswordFile = code == 0
	got.Env = inst.Env("^fusion")
	return got
}

func TestFusion(t *testing.T) {
	const baseline = `
external_url: https://fusion.example.com
oidc:
  issuer: %s
  client_id: fusion
  client_secret: %s
`

	cases := []struct {
		name     string
		options  string
		wantFail bool
		env      map[string]string
	}{
		{name: "defaults"},
		{
			name: "optional settings",
			options: `
oidc:
  allowed_user: someone@example.com
fever_username: reader
allow_private_feeds: true
`,
			env: map[string]string{
				"FUSION_OIDC_ALLOWED_USER":   "someone@example.com",
				"FUSION_FEVER_USERNAME":      "reader",
				"FUSION_ALLOW_PRIVATE_FEEDS": "true",
			},
		},
		{
			name:    "fever disabled",
			options: `fever_username: ""`,
			env:     map[string]string{"FUSION_FEVER_USERNAME": ""},
		},
		{
			name:    "other external url",
			options: "external_url: https://rss.example.org",
			env:     map[string]string{"FUSION_OIDC_REDIRECT_URI": "https://rss.example.org/api/oidc/callback"},
		},
		{name: "external url without scheme", options: "external_url: fusion.example.com", wantFail: true},
		{name: "missing external url", options: `external_url: ""`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
		{name: "missing issuer", options: `oidc: {issuer: ""}`, wantFail: true},
		{name: "missing client secret", options: `oidc: {client_secret: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			oidc := testhelpers.NewOIDC(t)
			secret := testhelpers.Secret(t)
			base := fmt.Sprintf(baseline, oidc.Issuer(), secret)
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			got := probe(t, addon.Run(t, base, tc.options))
			want := result{OIDCEnabled: http.StatusOK, PasswordFile: true, Env: testhelpers.Overlay(map[string]string{
				"FUSION_PASSWORD":           got.Env["FUSION_PASSWORD"],
				"FUSION_DB_PATH":            "/data/fusion.db",
				"FUSION_PORT":               "8080",
				"FUSION_OIDC_ISSUER":        oidc.Issuer(),
				"FUSION_OIDC_CLIENT_ID":     "fusion",
				"FUSION_OIDC_CLIENT_SECRET": secret,
				"FUSION_OIDC_REDIRECT_URI":  "https://fusion.example.com/api/oidc/callback",
				"FUSION_FEVER_USERNAME":     "fusion",
			}, tc.env)}
			require.Equal(t, want, got)
		})
	}
}
