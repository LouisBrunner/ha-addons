package connector

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/coder/websocket"
	"github.com/rs/zerolog"
)

const (
	dialTimeout      = 30 * time.Second
	stdioStopTimeout = 3 * time.Second
	maxFrameBytes    = 10 * 1024 * 1024
)

var errBadCredentials = errors.New("agent rejected the credentials")

func dialTransport(ctx context.Context, cfg *AgentConfig, log zerolog.Logger) (io.ReadWriteCloser, error) {
	if cfg.Transport == transportStdio {
		return dialStdio(ctx, cfg, log)
	}
	return dialWebSocket(ctx, cfg, log)
}

type stdioTransport struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	log    zerolog.Logger
}

func dialStdio(ctx context.Context, cfg *AgentConfig, log zerolog.Logger) (io.ReadWriteCloser, error) {
	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	cmd.Env = os.Environ()
	for _, nv := range cfg.Env {
		cmd.Env = append(cmd.Env, nv.Name+"="+nv.Value)
	}
	cmd.WaitDelay = stdioStopTimeout
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}
	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", cfg.Command, err)
	}
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			log.Info().Str("stream", "stderr").Msg(scanner.Text())
		}
		err := scanner.Err()
		if err != nil {
			log.Warn().Err(err).Msg("Failed to read agent stderr")
		}
	}()
	return &stdioTransport{cmd: cmd, stdin: stdin, stdout: stdout, log: log}, nil
}

func (me *stdioTransport) Read(p []byte) (int, error) {
	return me.stdout.Read(p)
}

func (me *stdioTransport) Write(p []byte) (int, error) {
	return me.stdin.Write(p)
}

func (me *stdioTransport) Close() error {
	closeErr := me.stdin.Close()
	timer := time.AfterFunc(stdioStopTimeout, func() {
		err := me.cmd.Process.Kill()
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			me.log.Warn().Err(err).Msg("Failed to kill agent process")
		}
	})
	defer timer.Stop()
	waitErr := me.cmd.Wait()
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		waitErr = nil
	}
	return errors.Join(closeErr, waitErr)
}

type webSocketTransport struct {
	conn   *websocket.Conn
	ctx    context.Context
	cancel context.CancelFunc
	log    zerolog.Logger
	reader *io.PipeReader
	writer *io.PipeWriter
	out    []byte
}

func dialWebSocket(ctx context.Context, cfg *AgentConfig, log zerolog.Logger) (io.ReadWriteCloser, error) {
	header := http.Header{}
	for _, nv := range cfg.Headers {
		header.Add(nv.Name, nv.Value)
	}
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, cfg.URL, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			return nil, fmt.Errorf("%w: %s", errBadCredentials, resp.Status)
		}
		return nil, fmt.Errorf("websocket dial: %w", err)
	}
	log.Debug().Str("connection_id", resp.Header.Get("Acp-Connection-Id")).Msg("WebSocket connected")
	return newWebSocketTransport(ctx, conn, log), nil
}

func newWebSocketTransport(ctx context.Context, conn *websocket.Conn, log zerolog.Logger) *webSocketTransport {
	conn.SetReadLimit(maxFrameBytes)
	reader, writer := io.Pipe()
	transportCtx, cancel := context.WithCancel(ctx)
	me := &webSocketTransport{conn: conn, ctx: transportCtx, cancel: cancel, log: log, reader: reader, writer: writer}
	go me.readFrames()
	return me
}

func (me *webSocketTransport) readFrames() {
	for {
		msgType, data, err := me.conn.Read(me.ctx)
		if err != nil {
			me.writer.CloseWithError(err)
			return
		}
		if msgType != websocket.MessageText {
			continue
		}
		var line bytes.Buffer
		err = json.Compact(&line, data)
		if err != nil {
			me.log.Warn().Err(err).Msg("Dropping invalid JSON frame")
			continue
		}
		line.WriteByte('\n')
		_, err = me.writer.Write(line.Bytes())
		if err != nil {
			return
		}
	}
}

func (me *webSocketTransport) Read(p []byte) (int, error) {
	return me.reader.Read(p)
}

func (me *webSocketTransport) Write(p []byte) (int, error) {
	me.out = append(me.out, p...)
	for {
		end := bytes.IndexByte(me.out, '\n')
		if end < 0 {
			return len(p), nil
		}
		frame := me.out[:end]
		me.out = me.out[end+1:]
		if len(frame) == 0 {
			continue
		}
		err := me.conn.Write(me.ctx, websocket.MessageText, frame)
		if err != nil {
			return 0, err
		}
	}
}

func (me *webSocketTransport) Close() error {
	err := me.conn.Close(websocket.StatusNormalClosure, "")
	me.cancel()
	return err
}
