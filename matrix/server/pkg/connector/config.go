package connector

import (
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"

	up "go.mau.fi/util/configupgrade"
)

//go:embed example-config.yaml
var ExampleConfig string

const (
	transportWebSocket = "websocket"
	transportStdio     = "stdio"
	defaultCWD         = "/"
)

var (
	agentIDPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	webSocketSchemes = []string{"ws", "wss", "http", "https"}
)

type NameValue struct {
	Name  string `yaml:"name"`
	Value string `yaml:"value"`
}

type AgentConfig struct {
	ID        string      `yaml:"id"`
	Name      string      `yaml:"name"`
	Transport string      `yaml:"transport"`
	URL       string      `yaml:"url"`
	Headers   []NameValue `yaml:"headers"`
	Command   string      `yaml:"command"`
	Args      []string    `yaml:"args"`
	Env       []NameValue `yaml:"env"`
	CWD       string      `yaml:"cwd"`
}

type Config struct {
	Agents             []AgentConfig `yaml:"agents"`
	EditIntervalMS     int           `yaml:"edit_interval_ms"`
	PermissionTimeoutS int           `yaml:"permission_timeout_s"`
}

func (me *Config) agent(id string) *AgentConfig {
	for i := range me.Agents {
		if me.Agents[i].ID == id {
			return &me.Agents[i]
		}
	}
	return nil
}

func (me *Config) Validate() error {
	var errs []error
	if me.EditIntervalMS <= 0 {
		errs = append(errs, errors.New("edit_interval_ms must be positive"))
	}
	if me.PermissionTimeoutS <= 0 {
		errs = append(errs, errors.New("permission_timeout_s must be positive"))
	}
	seen := map[string]bool{}
	for i := range me.Agents {
		agent := &me.Agents[i]
		if agent.CWD == "" {
			agent.CWD = defaultCWD
		}
		if agent.Name == "" {
			agent.Name = agent.ID
		}
		if seen[agent.ID] {
			errs = append(errs, fmt.Errorf("agents[%d]: duplicate id %q", i, agent.ID))
		}
		seen[agent.ID] = true
		for _, err := range agent.validate() {
			errs = append(errs, fmt.Errorf("agents[%d] (%q): %w", i, agent.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (me *AgentConfig) validate() []error {
	var errs []error
	if !agentIDPattern.MatchString(me.ID) {
		errs = append(errs, errors.New("id must match [a-z0-9][a-z0-9_-]*"))
	}
	if !path.IsAbs(me.CWD) {
		errs = append(errs, fmt.Errorf("cwd %q must be an absolute path", me.CWD))
	}
	switch me.Transport {
	case transportWebSocket:
		errs = append(errs, me.validateWebSocket()...)
	case transportStdio:
		if me.Command == "" {
			errs = append(errs, errors.New("command is required for the stdio transport"))
		}
	default:
		errs = append(errs, fmt.Errorf("unknown transport %q (expected %s or %s)", me.Transport, transportWebSocket, transportStdio))
	}
	for _, nv := range slices.Concat(me.Headers, me.Env) {
		if nv.Name == "" {
			errs = append(errs, errors.New("headers and env entries need a name"))
		}
	}
	return errs
}

func (me *AgentConfig) validateWebSocket() []error {
	if me.URL == "" {
		return []error{errors.New("url is required for the websocket transport")}
	}
	parsed, err := url.Parse(me.URL)
	if err != nil {
		return []error{fmt.Errorf("invalid url: %w", err)}
	}
	if !slices.Contains(webSocketSchemes, parsed.Scheme) || parsed.Host == "" {
		return []error{fmt.Errorf("url %q must be an absolute ws, wss, http or https URL", me.URL)}
	}
	return nil
}

func (me *Connector) GetConfig() (example string, data any, upgrader up.Upgrader) {
	return ExampleConfig, &me.Config, &up.StructUpgrader{
		SimpleUpgrader: up.SimpleUpgrader(upgradeConfig),
		Base:           ExampleConfig,
	}
}

func (me *Connector) ValidateConfig() error {
	return me.Config.Validate()
}

func upgradeConfig(helper up.Helper) {
	helper.Copy(up.List, "agents")
	helper.Copy(up.Int, "edit_interval_ms")
	helper.Copy(up.Int, "permission_timeout_s")
}
