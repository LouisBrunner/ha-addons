package rtspfixer_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LouisBrunner/ha-addons/_common/testhelpers"
)

const (
	rtspPort      = "6666"
	thumbnailPort = "6667"
	sdp           = `v=0
o=- 0 0 IN IP4 127.0.0.1
s=Stream
c=IN IP4 0.0.0.0
t=0 0
m=video 0 RTP/AVP 96
a=rtpmap:96 H264/90000
a=control:trackID=0
`
)

func crlf(lines ...string) string {
	return strings.Join(lines, "\r\n") + "\r\n"
}

func fakeCamera(t *testing.T) string {
	l, addr := testhelpers.HostListener(t)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serveCamera(conn)
		}
	}()
	return addr
}

func serveCamera(conn net.Conn) {
	defer conn.Close()
	tp := textproto.NewReader(bufio.NewReader(conn))
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		header, err := tp.ReadMIMEHeader()
		if err != nil {
			return
		}
		method, _, _ := strings.Cut(line, " ")
		lines := []string{"RTSP/1.0 200 OK", "CSeq: " + header.Get("Cseq")}
		body := ""
		switch method {
		case "OPTIONS":
			lines = append(lines, "Public: OPTIONS, DESCRIBE, SETUP, PLAY, TEARDOWN")
		case "DESCRIBE":
			lines = append(lines, "Content-Type: application/sdp")
			body = strings.ReplaceAll(sdp, "\n", "\r\n")
		case "SETUP":
			lines = append(lines, "Session: abc;timeout=60", "Transport: RTP/AVP;unicast;interleaved=0-1")
		}
		lines = append(lines, "Content-Length: "+strconv.Itoa(len(body)), "")
		_, err = fmt.Fprint(conn, crlf(lines...)+body)
		if err != nil {
			return
		}
	}
}

type rtspClient struct {
	t    *testing.T
	conn net.Conn
	tp   *textproto.Reader
	cseq int
}

func dial(t *testing.T, addr string) *rtspClient {
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return &rtspClient{t: t, conn: conn, tp: textproto.NewReader(bufio.NewReader(conn))}
}

func (me *rtspClient) call(method, url string, headers ...string) (string, textproto.MIMEHeader, string) {
	me.cseq++
	req := crlf(append([]string{fmt.Sprintf("%s %s RTSP/1.0", method, url), fmt.Sprintf("CSeq: %d", me.cseq)}, append(headers, "")...)...)
	require.NoError(me.t, me.conn.SetDeadline(time.Now().Add(30*time.Second)))
	_, err := me.conn.Write([]byte(req))
	require.NoError(me.t, err)
	status, err := me.tp.ReadLine()
	if errors.Is(err, io.EOF) {
		return "connection closed", nil, ""
	}
	require.NoError(me.t, err)
	header, err := me.tp.ReadMIMEHeader()
	require.NoError(me.t, err)
	length := 0
	if raw := header.Get("Content-Length"); raw != "" {
		length, err = strconv.Atoi(raw)
		require.NoError(me.t, err)
	}
	body := make([]byte, length)
	for read := 0; read < length; {
		n, err := me.tp.R.Read(body[read:])
		require.NoError(me.t, err)
		read += n
	}
	return status, header, string(body)
}

type call struct {
	method  string
	url     string
	headers []string
}

type reply struct {
	Status string
	SDP    bool
}

type result struct {
	Replies    []reply
	Thumbnails map[string]int
	Env        map[string]string
}

type stream struct {
	Name   string
	Camera string
	Fix    bool
}

func probe(t *testing.T, inst *testhelpers.Instance, streams []stream, calls []call) result {
	t.Helper()
	got := result{Thumbnails: map[string]int{}}
	client := dial(t, inst.Address(rtspPort))
	for _, c := range calls {
		status, _, body := client.call(c.method, c.url, c.headers...)
		got.Replies = append(got.Replies, reply{Status: status, SDP: strings.Contains(body, "H264")})
	}
	for _, s := range streams {
		got.Thumbnails[s.Name], _ = inst.Get(thumbnailPort, "/"+s.Name)
	}
	got.Env = inst.Env("^/server")
	return got
}

func TestRTSPFixer(t *testing.T) {
	const baseline = `
streams:
{{- range .Streams }}
  - name: {{ .Name }}
    url: rtsp://{{ .Camera }}/stream
    fix_force_tcp_in_transport: {{ .Fix }}
{{- end }}
`
	accept := []string{"Accept: application/sdp"}
	describe := func(name string) call {
		return call{method: "DESCRIBE", url: "rtsp://proxy/" + name, headers: accept}
	}
	setup := func(name string) call {
		return call{method: "SETUP", url: "rtsp://proxy/" + name + "/trackID=0", headers: []string{"Transport: RTP/AVP/TCP;unicast;interleaved=0-1"}}
	}
	ok := reply{Status: "RTSP/1.0 200 OK"}
	described := reply{Status: "RTSP/1.0 200 OK", SDP: true}
	gatewayError := reply{Status: "RTSP/1.0 504 Gateway error"}

	cases := []struct {
		name     string
		streams  []stream
		calls    []call
		wantFail bool
		replies  []reply
	}{
		{name: "stream proxied from camera", streams: []stream{{Name: "porch"}}, calls: []call{describe("porch")}, replies: []reply{described}},
		{
			name:    "several streams",
			streams: []stream{{Name: "porch"}, {Name: "garage"}},
			calls:   []call{describe("porch"), describe("garage")},
			replies: []reply{described, described},
		},
		{
			name:    "unknown stream is refused",
			streams: []stream{{Name: "porch"}},
			calls:   []call{describe("unknown")},
			replies: []reply{{Status: "RTSP/1.0 404 stream not found"}},
		},
		{
			name:    "transport forced to tcp",
			streams: []stream{{Name: "porch", Fix: true}},
			calls:   []call{describe("porch"), setup("porch")},
			replies: []reply{described, ok},
		},
		{
			name:    "transport fix applies per stream",
			streams: []stream{{Name: "porch", Fix: true}, {Name: "garage"}},
			calls:   []call{describe("garage"), setup("garage")},
			replies: []reply{described, gatewayError},
		},
		{
			name:    "transport left as sent by camera",
			streams: []stream{{Name: "porch"}},
			calls:   []call{describe("porch"), setup("porch")},
			replies: []reply{described, gatewayError},
		},
		{name: "no streams", wantFail: true},
	}
	addon := testhelpers.New(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.wantFail {
				inst := addon.Start(t, "streams: []")
				require.NotZero(t, inst.WaitExit(testhelpers.StartupFailureTimeout))
				return
			}
			streams := make([]stream, len(tc.streams))
			var streamsEnv []string
			thumbnails := map[string]int{}
			for i, s := range tc.streams {
				s.Camera = fakeCamera(t)
				streams[i] = s
				streamsEnv = append(streamsEnv, fmt.Sprintf(`{"fix_force_tcp_in_transport":%t,"name":"%s","url":"rtsp://%s/stream"}`, s.Fix, s.Name, s.Camera))
				thumbnails[s.Name] = http.StatusOK
			}
			inst := addon.Run(t, testhelpers.Render(t, baseline, struct{ Streams []stream }{streams}))
			want := result{
				Replies:    tc.replies,
				Thumbnails: thumbnails,
				Env: map[string]string{
					"STREAMS":         strings.Join(streamsEnv, "\n"),
					"DEBUG":           "false",
					"PORT":            "6666",
					"PORT_THUMBNAILS": "6667",
				},
			}
			require.Equal(t, want, probe(t, inst, streams, tc.calls))
		})
	}
}
