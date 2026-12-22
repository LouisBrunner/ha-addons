package yarr_test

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
	hostname     = "rss.example.com"
	providerName = "Acme ID"
)

type result struct {
	Root          int
	Fever         int
	FeverAPI      bool
	ProviderShown bool
}

func probe(t *testing.T, inst *testhelpers.Instance, basePath string) result {
	t.Helper()
	var got result
	got.Root, _, _ = inst.GetHost(proxyPort, hostname, basePath+"/")
	var body string
	got.Fever, _, body = inst.GetHost(proxyPort, hostname, basePath+"/fever/?api")
	got.FeverAPI = strings.Contains(body, "api_version")
	_, _, login := inst.GetHost(proxyPort, hostname, "/oauth2/sign_in")
	got.ProviderShown = strings.Contains(login, providerName)
	return got
}

func TestYarr(t *testing.T) {
	const baseline = `
hostname: %s
oidc:
  issuer: %s
  client_id: yarr
  client_secret: %s
`
	const fever = `fever_password: e2e-fever-3f9a1c7d52b84e60`
	const underBasePath = `base_path: /rss`
	const feverUnderBasePath = `
fever_password: e2e-fever-3f9a1c7d52b84e60
base_path: /rss
`

	loginOnly := result{Root: http.StatusFound, Fever: http.StatusFound}
	feverOpen := result{Root: http.StatusFound, Fever: http.StatusOK, FeverAPI: true}

	cases := []struct {
		name     string
		options  string
		basePath string
		wantFail bool
		want     result
	}{
		{name: "everything behind login", want: loginOnly},
		{name: "fever bypasses login", options: fever, want: feverOpen},
		{name: "login under base path", options: underBasePath, basePath: "/rss", want: loginOnly},
		{name: "fever under base path", options: feverUnderBasePath, basePath: "/rss", want: feverOpen},
		{name: "provider name", options: "oidc: {provider_name: Acme ID}", want: result{Root: http.StatusFound, Fever: http.StatusFound, ProviderShown: true}},
		{name: "hostname with scheme", options: "hostname: https://rss.example.com", wantFail: true},
		{name: "missing hostname", options: `hostname: ""`, wantFail: true},
		{name: "missing issuer", options: `oidc: {issuer: ""}`, wantFail: true},
		{name: "missing client id", options: `oidc: {client_id: ""}`, wantFail: true},
		{name: "missing client secret", options: `oidc: {client_secret: ""}`, wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			oidc := testhelpers.NewOIDC(t)
			base := fmt.Sprintf(baseline, hostname, oidc.Issuer(), testhelpers.Secret(t))
			if tc.wantFail {
				inst := addon.Start(t, base, tc.options)
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			require.Equal(t, tc.want, probe(t, addon.Run(t, base, tc.options), tc.basePath))
		})
	}
}
