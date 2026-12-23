package testhelpers

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.yaml.in/yaml/v3"
)

var runtimeEnv = regexp.MustCompile(`^(HOME|PWD|OLDPWD|SHLVL|_|TERM|PATH|LOG_FD|__BASHIO_[A-Z_]+)=|^HOSTNAME=[0-9a-f]{12}$`)

const (
	supervisorToken = "e2e-token"
	healthyTimeout  = 5 * time.Minute
	requestTimeout  = 30 * time.Second
	exitPollEvery   = 500 * time.Millisecond

	// StartupFailureTimeout is how long a misconfigured add-on gets to exit.
	StartupFailureTimeout = 2 * time.Minute
)

// Start boots the add-on with the given options without waiting for it; each YAML document is merged over the previous one, starting from the defaults of config.yaml.
func (me *Addon) Start(t *testing.T, optionsYAML ...string) *Instance {
	t.Helper()
	return me.start(t, optionsYAML, nil)
}

// Run is Start followed by waiting for the image's HEALTHCHECK to pass.
func (me *Addon) Run(t *testing.T, optionsYAML ...string) *Instance {
	t.Helper()
	inst := me.start(t, optionsYAML, wait.ForHealthCheck().WithStartupTimeout(healthyTimeout))
	inst.watchResources()
	return inst
}

func (me *Addon) start(t *testing.T, optionsYAML []string, strategy wait.Strategy) *Instance {
	t.Helper()
	options := map[string]any{}
	merge(options, me.config.Options)
	for _, doc := range optionsYAML {
		var override map[string]any
		err := yaml.Unmarshal([]byte(doc), &override)
		if err != nil {
			t.Fatalf("invalid options YAML: %v", err)
		}
		merge(options, override)
	}
	body, err := json.Marshal(map[string]any{"result": "ok", "data": options})
	if err != nil {
		t.Fatal(err)
	}

	supervisorAddr := HostServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/addons/self/options/config" || r.Header.Get("Authorization") != "Bearer "+supervisorToken {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, werr := w.Write(body)
		if werr != nil {
			t.Errorf("supervisor mock: %v", werr)
		}
	}))

	ports := make([]string, 0, len(me.config.Ports))
	for p := range me.config.Ports {
		ports = append(ports, p)
	}

	req := testcontainers.ContainerRequest{
		Image:        me.image,
		ExposedPorts: ports,
		Env: map[string]string{
			"SUPERVISOR_API":   "http://" + supervisorAddr,
			"SUPERVISOR_TOKEN": supervisorToken,
		},
		HostConfigModifier: func(hc *container.HostConfig) {
			hc.ExtraHosts = append(hc.ExtraHosts, hostName+":host-gateway")
			hc.Tmpfs = map[string]string{"/data": ""}
		},
		WaitingFor: strategy,
	}
	for path, content := range me.files {
		req.Files = append(req.Files, testcontainers.ContainerFile{
			Reader:            strings.NewReader(content),
			ContainerFilePath: path,
			FileMode:          0o644,
		})
	}
	c, err := testcontainers.GenericContainer(t.Context(), testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
	testcontainers.CleanupContainer(t, c)
	inst := &Instance{t: t, container: c}
	if err != nil {
		t.Fatalf("starting add-on: %v\n%s", err, inst.Logs())
	}
	return inst
}

type Instance struct {
	t         *testing.T
	container testcontainers.Container
}

func (me *Instance) Logs() string {
	if me.container == nil {
		return ""
	}
	r, err := me.container.Logs(me.t.Context())
	if err != nil {
		return ""
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		me.t.Fatal(err)
	}
	return string(b)
}

func (me *Instance) Address(port string) string {
	me.t.Helper()
	host, err := me.container.Host(me.t.Context())
	if err != nil {
		me.t.Fatal(err)
	}
	mapped, err := me.container.MappedPort(me.t.Context(), port+"/tcp")
	if err != nil {
		me.t.Fatal(err)
	}
	return net.JoinHostPort(host, mapped.Port())
}

func (me *Instance) WaitExit(timeout time.Duration) int {
	me.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, err := me.container.State(me.t.Context())
		if err != nil {
			me.t.Fatal(err)
		}
		if !st.Running {
			return st.ExitCode
		}
		time.Sleep(exitPollEvery)
	}
	me.t.Fatalf("container still running after %s\n%s", timeout, me.Logs())
	return -1
}

// Exec runs a command inside the container as root and returns its exit code and output.
func (me *Instance) Exec(cmd ...string) (int, string) {
	me.t.Helper()
	return me.execAs("root", cmd...)
}

func (me *Instance) execAs(user string, cmd ...string) (int, string) {
	me.t.Helper()
	code, r, err := me.container.Exec(me.t.Context(), cmd, tcexec.Multiplexed(), tcexec.WithUser(user))
	if err != nil {
		me.t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		me.t.Fatal(err)
	}
	return code, string(b)
}

// Get requests a path on a container TCP port and returns the status code and body, without following redirects.
func (me *Instance) Get(port, path string) (int, string) {
	me.t.Helper()
	status, _, body := me.Do(Request{Port: port, Path: path})
	return status, body
}

// Request describes an HTTP call to a container port; Scheme defaults to http and TLS certificates are not verified.
type Request struct {
	Method string
	Scheme string
	Port   string
	Host   string
	Path   string
	Body   string
}

func (me *Instance) Do(r Request) (int, http.Header, string) {
	me.t.Helper()
	if r.Method == "" {
		r.Method = http.MethodGet
	}
	if r.Scheme == "" {
		r.Scheme = "http"
	}
	client := &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives:     true,
			ExpectContinueTimeout: requestTimeout,
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: true, ServerName: r.Host},
		},
	}
	req, err := http.NewRequestWithContext(me.t.Context(), r.Method, r.Scheme+"://"+me.Address(r.Port)+r.Path, strings.NewReader(r.Body))
	if err != nil {
		me.t.Fatal(err)
	}
	if r.Host != "" {
		req.Host = r.Host
	}
	if r.Body != "" {
		req.Header.Set("Expect", "100-continue")
	}
	resp, err := client.Do(req)
	if err != nil {
		me.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		me.t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(b)
}

// Env returns the whole environment of the first process whose command line matches pattern, without what comes from the image or the container runtime.
func (me *Instance) Env(pattern string) map[string]string {
	me.t.Helper()
	_, pid := me.Exec("sh", "-c", fmt.Sprintf(`pgrep -f '%s' | head -n 1`, pattern))
	pid = strings.TrimSpace(pid)
	_, owner := me.Exec("stat", "-c", "%u", "/proc/"+pid)
	_, out := me.execAs(strings.TrimSpace(owner), "cat", "/proc/"+pid+"/environ")
	info, err := me.container.Inspect(me.t.Context())
	if err != nil {
		me.t.Fatal(err)
	}
	inherited := map[string]bool{}
	for _, kv := range info.Config.Env {
		inherited[kv] = true
	}
	env := map[string]string{}
	for line := range strings.SplitSeq(out, "\x00") {
		key, value, found := strings.Cut(line, "=")
		if !found || inherited[line] || runtimeEnv.MatchString(line) {
			continue
		}
		env[key] = value
	}
	return env
}
