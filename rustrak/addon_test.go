package rustrak_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const (
	proxyPort    = "3000"
	hostname     = "errors.example.com"
	providerName = "Acme ID"
)

type result struct {
	Dashboard     int
	Projects      int
	Envelope      int
	Store         int
	Cron          int
	ProviderShown bool
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	got.Dashboard, _, _ = inst.GetHost(proxyPort, hostname, "/")
	got.Projects, _, _ = inst.GetHost(proxyPort, hostname, "/api/projects")
	got.Envelope, _, _ = inst.Do(testhelpers.Request{Method: http.MethodPost, Port: proxyPort, Host: hostname, Path: "/api/1/envelope/"})
	got.Store, _, _ = inst.Do(testhelpers.Request{Method: http.MethodPost, Port: proxyPort, Host: hostname, Path: "/api/1/store/"})
	got.Cron, _, _ = inst.GetHost(proxyPort, hostname, "/api/1/cron/nightly/key")
	_, _, login := inst.GetHost(proxyPort, hostname, "/oauth2/sign_in")
	got.ProviderShown = strings.Contains(login, providerName)
	return got
}

func TestRustrak(t *testing.T) {
	const baseline = `
hostname: %s
oidc:
  issuer: %s
  client_id: rustrak
  client_secret: %s
admin:
  email: admin@example.com
  password: %s
`

	ingestOnly := result{
		Dashboard: http.StatusFound,
		Projects:  http.StatusFound,
		Envelope:  http.StatusUnauthorized,
		Store:     http.StatusUnauthorized,
		Cron:      http.StatusUnauthorized,
	}
	withProvider := ingestOnly
	withProvider.ProviderShown = true

	cases := []struct {
		name     string
		options  string
		wantFail bool
		want     result
	}{
		{name: "only ingest is public", want: ingestOnly},
		{name: "provider name", options: "oidc: {provider_name: Acme ID}", want: withProvider},
		{name: "hostname with scheme", options: "hostname: https://errors.example.com", wantFail: true},
		{name: "missing hostname", options: `hostname: ""`, wantFail: true},
		{name: "missing issuer", options: `oidc: {issuer: ""}`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
		{name: "missing client secret", options: `oidc: {client_secret: ""}`, wantFail: true},
		{name: "missing admin email", options: `admin: {email: ""}`, wantFail: true},
		{name: "missing admin password", options: `admin: {password: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			oidc := testhelpers.NewOIDC(t)
			base := fmt.Sprintf(baseline, hostname, oidc.Issuer(), testhelpers.Secret(t), testhelpers.Secret(t))
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			require.Equal(t, tc.want, probe(t, addon.Run(t, base, tc.options)))
		})
	}
}
