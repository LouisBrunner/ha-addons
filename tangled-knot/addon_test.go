package tangledknot_test

import (
	"bufio"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const (
	httpPort    = "5555"
	sshPort     = "22"
	dialTimeout = 10 * time.Second
)

type result struct {
	HTTP        int
	SSHProtocol string
	Repos       bool
	HostKeys    bool
	Env         map[string]string
}

func probe(t *testing.T, inst *testhelpers.Instance) result {
	t.Helper()
	var got result
	got.HTTP, _ = inst.Get(httpPort, "/")
	conn, err := net.DialTimeout("tcp", inst.Address(sshPort), dialTimeout)
	require.NoError(t, err)
	defer conn.Close()
	banner, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)
	got.SSHProtocol, _, _ = strings.Cut(strings.TrimSpace(banner), "-OpenSSH")
	code, _ := inst.Exec("test", "-d", "/data/repositories")
	got.Repos = code == 0
	code, _ = inst.Exec("test", "-s", "/data/ssh_host_ed25519_key")
	got.HostKeys = code == 0
	got.Env = inst.Env("[k]not server")
	return got
}

func TestKnot(t *testing.T) {
	const baseline = `
hostname: git.example.com
owner_did: did:plc:abcdefghijklmnopqrstuvwx
`

	cases := []struct {
		name     string
		options  string
		wantFail bool
		env      map[string]string
	}{
		{name: "serves http and ssh"},
		{
			name: "other hostname and owner",
			options: `
hostname: knot.example.org
owner_did: did:web:example.org
`,
			env: map[string]string{"KNOT_SERVER_HOSTNAME": "knot.example.org", "KNOT_SERVER_OWNER": "did:web:example.org"},
		},
		{name: "missing hostname", options: `hostname: ""`, wantFail: true},
		{name: "missing owner", options: `owner_did: ""`, wantFail: true},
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
			want := result{
				HTTP:        http.StatusOK,
				SSHProtocol: "SSH-2.0",
				Repos:       true,
				HostKeys:    true,
				Env: testhelpers.Overlay(map[string]string{
					"KNOT_SERVER_HOSTNAME":             "git.example.com",
					"KNOT_SERVER_OWNER":                "did:plc:abcdefghijklmnopqrstuvwx",
					"KNOT_SERVER_DB_PATH":              "/data/knotserver.db",
					"KNOT_REPO_SCAN_PATH":              "/data/repositories",
					"KNOT_SERVER_INTERNAL_LISTEN_ADDR": "0.0.0.0:5555",
				}, tc.env),
			}
			require.Equal(t, want, probe(t, addon.Run(t, baseline, tc.options)))
		})
	}
}
