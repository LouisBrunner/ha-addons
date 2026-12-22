package dashy_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const appPort = "8080"

type result struct {
	Status int
	Conf   map[string]any
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	got.Status, _ = inst.Get(appPort, "/")
	_, raw := inst.Exec("cat", "/data/conf.yml")
	got.Conf = testhelpers.Parse(t, raw)
	return got
}

func TestDashy(t *testing.T) {
	const baseline = `
external_url: https://dashy.example.com
oidc:
  issuer: https://id.example.com
  client_id: dashy
`
	const conf = `
pageInfo: {title: Dashy, description: Home dashboard}
appConfig:
  theme: colorful
  disableConfigurationForNonAdmin: true
  auth:
    enableOidc: true
    oidc:
      clientId: dashy
      endpoint: https://id.example.com
      scope: openid profile email
      enableSilentRenew: true
sections: []
`

	cases := []struct {
		name     string
		options  string
		wantFail bool
		patch    string
	}{
		{name: "oidc applied to dashboard"},
		{
			name: "admin group",
			options: `
oidc:
  admin_group: admins
`,
			patch: `appConfig: {auth: {oidc: {scope: openid profile email groups, adminGroup: admins}}}`,
		},
		{
			name:    "other issuer and client",
			options: "oidc: {issuer: \"https://sso.example.org\", client_id: board}",
			patch:   `appConfig: {auth: {oidc: {endpoint: "https://sso.example.org", clientId: board}}}`,
		},
		{name: "external url without scheme", options: "external_url: dashy.example.com", wantFail: true},
		{name: "missing external url", options: `external_url: ""`, wantFail: true},
		{name: "missing issuer", options: `oidc: {issuer: ""}`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.wantFail {
				inst := addon.Start(t, baseline, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			want := result{Status: http.StatusOK, Conf: testhelpers.Patch(t, conf, tc.patch)}
			require.Equal(t, want, probe(t, addon.Run(t, baseline, tc.options)))
		})
	}
}
