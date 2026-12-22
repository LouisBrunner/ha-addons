package glance_test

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
	providerName = "Acme ID"
	hostname     = "glance.example.com"
)

type result struct {
	Root          int
	RootRedirect  string
	UnknownHost   int
	ProviderShown bool
	DashboardFile bool
}

func probe(t *testing.T, inst *testhelpers.Instance, host string) result {
	t.Helper()
	var got result
	var headers http.Header
	got.Root, headers, _ = inst.GetHost(proxyPort, host, "/")
	got.RootRedirect = headers.Get("Location")
	got.UnknownHost, _, _ = inst.GetHost(proxyPort, "other.example.com", "/")
	_, _, login := inst.GetHost(proxyPort, host, "/oauth2/sign_in")
	got.ProviderShown = strings.Contains(login, providerName)
	code, _ := inst.Exec("test", "-s", "/data/glance.yml")
	got.DashboardFile = code == 0
	return got
}

func TestGlance(t *testing.T) {
	const baseline = `
hostname: %s
oidc:
  issuer: %s
  client_id: glance
  client_secret: %s
`

	cases := []struct {
		name     string
		options  string
		wantFail bool
		want     result
	}{
		{
			name: "unauthenticated users are sent to login",
			want: result{Root: http.StatusFound, RootRedirect: "https://glance.example.com/oauth2/sign_in?rd=https://glance.example.com/", UnknownHost: http.StatusMisdirectedRequest, DashboardFile: true},
		},
		{
			name: "provider name on login page",
			options: fmt.Sprintf(`
oidc:
  provider_name: %s
`, providerName),
			want: result{Root: http.StatusFound, RootRedirect: "https://glance.example.com/oauth2/sign_in?rd=https://glance.example.com/", UnknownHost: http.StatusMisdirectedRequest, ProviderShown: true, DashboardFile: true},
		},
		{name: "hostname with scheme", options: "hostname: https://glance.example.com", wantFail: true},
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
			require.Equal(t, tc.want, probe(t, addon.Run(t, base, tc.options), hostname))
		})
	}
}
