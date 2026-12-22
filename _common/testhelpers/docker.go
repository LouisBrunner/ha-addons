package testhelpers

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

const hostName = "host.docker.internal"

// HostListener opens a TCP listener on all host interfaces and returns it with its address as seen from inside the add-on container.
func HostListener(t *testing.T) (net.Listener, string) {
	t.Helper()
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, net.JoinHostPort(hostName, strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
}

// HostServer serves handler on the host and returns its address as seen from inside the add-on container.
func HostServer(t *testing.T, handler http.Handler) string {
	t.Helper()
	l, addr := HostListener(t)
	srv := httptest.NewUnstartedServer(handler)
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return addr
}

func init() {
	if os.Getenv("DOCKER_HOST") != "" {
		return
	}
	out, err := exec.Command("docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
	if err != nil {
		return
	}
	host := strings.TrimSpace(string(out))
	if host == "" {
		return
	}
	err = os.Setenv("DOCKER_HOST", host)
	if err != nil {
		return
	}
	if os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE") == "" {
		err = os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock")
		if err != nil {
			return
		}
	}
}
