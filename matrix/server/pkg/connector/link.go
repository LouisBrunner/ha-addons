package connector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/rs/zerolog"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/bridgev2/status"
)

const (
	initializeTimeout   = 30 * time.Second
	defaultReconnectGap = 2 * time.Second
	maxReconnectGap     = 60 * time.Second
	bridgeName          = "acp-bridge"
	bridgeVersion       = "0.1.0"
)

var errNotConnected = errors.New("not connected to the agent")

type liveConn struct {
	conn *acp.ClientSideConnection
	caps acp.AgentCapabilities
	gen  int
}

type agentLink struct {
	cfg               *AgentConfig
	editInterval      time.Duration
	permissionTimeout time.Duration
	reconnectGap      time.Duration
	log               zerolog.Logger
	newSink           func(networkid.PortalKey) roomSink
	onState           func(status.BridgeState)

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	mu       sync.Mutex
	live     *liveConn
	gen      int
	sessions map[networkid.PortalKey]*session
	byID     map[acp.SessionId]*session
}

func newAgentLink(cfg *AgentConfig, settings *Config, log zerolog.Logger, newSink func(networkid.PortalKey) roomSink, onState func(status.BridgeState)) *agentLink {
	return &agentLink{
		cfg:               cfg,
		editInterval:      time.Duration(settings.EditIntervalMS) * time.Millisecond,
		permissionTimeout: time.Duration(settings.PermissionTimeoutS) * time.Second,
		reconnectGap:      defaultReconnectGap,
		log:               log,
		newSink:           newSink,
		onState:           onState,
		done:              make(chan struct{}),
		sessions:          map[networkid.PortalKey]*session{},
		byID:              map[acp.SessionId]*session{},
	}
}

func (me *agentLink) start(ctx context.Context) {
	me.ctx, me.cancel = context.WithCancel(ctx)
	go me.run()
}

func (me *agentLink) stop() {
	if me.cancel == nil {
		return
	}
	me.cancel()
	<-me.done
}

func (me *agentLink) connected() bool {
	me.mu.Lock()
	defer me.mu.Unlock()
	return me.live != nil
}

func (me *agentLink) current() (*liveConn, error) {
	me.mu.Lock()
	defer me.mu.Unlock()
	if me.live == nil {
		return nil, errNotConnected
	}
	return me.live, nil
}

func (me *agentLink) run() {
	defer close(me.done)
	failures := 0
	for {
		wasConnected, err := me.connectOnce()
		if me.ctx.Err() != nil {
			return
		}
		if errors.Is(err, errBadCredentials) {
			me.log.Err(err).Msg("Agent rejected the credentials, giving up")
			me.onState(status.BridgeState{StateEvent: status.StateBadCredentials, Error: "acp-bad-credentials", Info: map[string]any{"go_error": err.Error()}})
			return
		}
		errCode := status.BridgeStateErrorCode("acp-connect-fail")
		if wasConnected {
			failures = 0
			errCode = "acp-disconnected"
		}
		failures++
		me.log.Err(err).Int("failures", failures).Msg("Agent connection lost")
		me.onState(status.BridgeState{StateEvent: status.StateTransientDisconnect, Error: errCode, Info: map[string]any{"go_error": err.Error()}})
		select {
		case <-me.ctx.Done():
			return
		case <-time.After(min(time.Duration(failures)*me.reconnectGap, maxReconnectGap)):
		}
	}
}

func (me *agentLink) connectOnce() (bool, error) {
	transport, err := dialTransport(me.ctx, me.cfg, me.log.With().Str("component", "transport").Logger())
	if err != nil {
		return false, err
	}
	defer func() {
		closeErr := transport.Close()
		if closeErr != nil {
			me.log.Debug().Err(closeErr).Msg("Error while closing the transport")
		}
	}()
	conn := acp.NewClientSideConnection(&linkClient{link: me}, transport, transport)
	initCtx, cancel := context.WithTimeout(me.ctx, initializeTimeout)
	defer cancel()
	resp, err := conn.Initialize(initCtx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientInfo:      &acp.Implementation{Name: bridgeName, Version: bridgeVersion},
	})
	if err != nil {
		var reqErr *acp.RequestError
		if errors.As(err, &reqErr) && reqErr.Code == acp.NewAuthRequired(nil).Code {
			return false, fmt.Errorf("%w: %w", errBadCredentials, err)
		}
		return false, fmt.Errorf("initialize: %w", err)
	}
	me.mu.Lock()
	me.gen++
	me.live = &liveConn{conn: conn, caps: resp.AgentCapabilities, gen: me.gen}
	me.mu.Unlock()
	me.onState(status.BridgeState{StateEvent: status.StateConnected})
	select {
	case <-conn.Done():
	case <-me.ctx.Done():
	}
	me.mu.Lock()
	me.live = nil
	me.mu.Unlock()
	return true, errors.New("connection closed")
}

func (me *agentLink) sessionByID(id acp.SessionId) *session {
	me.mu.Lock()
	defer me.mu.Unlock()
	return me.byID[id]
}

func (me *agentLink) register(key networkid.PortalKey, id acp.SessionId, gen int) *session {
	sess := newSession(me, key, id, gen)
	me.mu.Lock()
	defer me.mu.Unlock()
	old := me.sessions[key]
	if old != nil {
		delete(me.byID, old.id)
	}
	me.sessions[key] = sess
	me.byID[id] = sess
	return sess
}

func (me *agentLink) unregister(sess *session) {
	me.mu.Lock()
	defer me.mu.Unlock()
	delete(me.byID, sess.id)
	if me.sessions[sess.key] == sess {
		delete(me.sessions, sess.key)
	}
}

func (me *agentLink) newSession(ctx context.Context, keyFor func(acp.SessionId) networkid.PortalKey) (*session, error) {
	live, err := me.current()
	if err != nil {
		return nil, err
	}
	resp, err := live.conn.NewSession(ctx, acp.NewSessionRequest{Cwd: me.cfg.CWD, McpServers: []acp.McpServer{}})
	if err != nil {
		return nil, fmt.Errorf("session/new: %w", err)
	}
	return me.register(keyFor(resp.SessionId), resp.SessionId, live.gen), nil
}

func (me *agentLink) existingSession(key networkid.PortalKey) *session {
	me.mu.Lock()
	defer me.mu.Unlock()
	return me.sessions[key]
}

func (me *agentLink) openSession(ctx context.Context, key networkid.PortalKey, sessionID string) (*session, error) {
	live, err := me.current()
	if err != nil {
		return nil, err
	}
	existing := me.existingSession(key)
	if existing != nil && existing.gen == live.gen {
		return existing, nil
	}
	if live.caps.LoadSession {
		sess := me.register(key, acp.SessionId(sessionID), live.gen)
		sess.setLoading(true)
		_, err = live.conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: sess.id, Cwd: me.cfg.CWD, McpServers: []acp.McpServer{}})
		sess.setLoading(false)
		if err == nil {
			return sess, nil
		}
		me.log.Warn().Err(err).Str("session_id", sessionID).Msg("session/load failed, starting a new session")
		me.unregister(sess)
	}
	sess, err := me.newSession(ctx, func(acp.SessionId) networkid.PortalKey { return key })
	if err != nil {
		return nil, err
	}
	sess.notice(resetNotice)
	return sess, nil
}
