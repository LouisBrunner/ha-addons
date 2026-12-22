package testhelpers

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

const maxBuildLogBytes = 4000

type Addon struct {
	dir    string
	config addonConfig
	image  string
}

type addonConfig struct {
	Slug    string         `yaml:"slug"`
	Version string         `yaml:"version"`
	Options map[string]any `yaml:"options"`
	Ports   map[string]any `yaml:"ports"`
}

type buildResult struct {
	once sync.Once
	err  error
}

var (
	buildsMu sync.Mutex
	builds   = map[string]*buildResult{}
)

// New builds, once per test binary, the add-on living in the current package directory.
func New(t *testing.T) *Addon {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	addon := &Addon{dir: dir}
	err = yaml.Unmarshal(raw, &addon.config)
	if err != nil {
		t.Fatal(err)
	}
	addon.image = "ha-addon-e2e-" + addon.config.Slug + ":latest"

	buildsMu.Lock()
	b, ok := builds[dir]
	if !ok {
		b = &buildResult{}
		builds[dir] = b
	}
	buildsMu.Unlock()
	b.once.Do(func() { b.err = addon.build(t) })
	if b.err != nil {
		t.Fatal(b.err)
	}
	return addon
}

func (me *Addon) build(t *testing.T) error {
	ctxDir, err := os.MkdirTemp("", "addon-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(ctxDir)
	err = copyTree(me.dir, ctxDir)
	if err != nil {
		return err
	}
	common := filepath.Join(repoRoot(me.dir), "_common", "rootfs")
	err = writeTarball(common, filepath.Join(ctxDir, "common.tar.gz"))
	if err != nil {
		return err
	}
	dockerfile := filepath.Join(ctxDir, "Dockerfile")
	raw, err := os.ReadFile(dockerfile)
	if err != nil {
		return err
	}
	patched := strings.ReplaceAll(string(raw), "ADD --unpack http://localhost:8787/common.tar.gz /", "ADD common.tar.gz /")
	err = os.WriteFile(dockerfile, []byte(patched), 0o644)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(t.Context(), "docker", "buildx", "build", "--load",
		"--build-arg", "BUILD_VERSION="+me.config.Version, "-t", me.image, ctxDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		log := string(out)
		if len(log) > maxBuildLogBytes {
			log = log[len(log)-maxBuildLogBytes:]
		}
		return fmt.Errorf("building %s: %w\n%s", me.config.Slug, err, log)
	}
	return nil
}
