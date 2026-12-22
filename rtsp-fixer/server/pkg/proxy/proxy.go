package proxy

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/base"
	"github.com/bluenviron/gortsplib/v4/pkg/headers"
)

var (
	errGatewayTimeout = &base.Response{
		StatusCode:    base.StatusGatewayTimeout,
		StatusMessage: "Gateway error",
	}
	errNotFound = &base.Response{
		StatusCode:    base.StatusNotFound,
		StatusMessage: "stream not found",
	}
	errNotImplemented = &base.Response{
		StatusCode: base.StatusNotImplemented,
	}
)

func wrapError(rsp *base.Response, err error) *base.Response {
	reply := *rsp
	reply.Body = []byte(err.Error())
	return &reply
}

func (me *server) OnDescribe(ctx *gortsplib.ServerHandlerOnDescribeCtx) (*base.Response, *gortsplib.ServerStream, error) {
	me.logger.Debugf("DESCRIBE request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil, nil
	}

	url := clt.config.URL
	me.logger.Debugf("Proxying DESCRIBE request to %s", url.String())
	desc, res, err := clt.Describe((*base.URL)(&url))
	if err != nil {
		me.logger.WithError(err).Errorf("error proxying DESCRIBE request")
		return wrapError(errGatewayTimeout, err), nil, nil
	}

	me.logger.Debugf("Got SDP %+v", desc)
	for _, media := range desc.Medias {
		me.logger.Debugf("Got SDP Media %+v", *media)
	}

	if clt.stream == nil {
		clt.stream = &gortsplib.ServerStream{
			Server: me.rtsp,
			Desc:   desc,
		}
		err = clt.stream.Initialize()
		if err != nil {
			me.logger.WithError(err).Errorf("error initializing stream")
			return wrapError(errGatewayTimeout, err), nil, nil
		}
	}

	return res, clt.stream, nil
}

func (me *server) OnSetup(ctx *gortsplib.ServerHandlerOnSetupCtx) (*base.Response, *gortsplib.ServerStream, error) {
	me.logger.Debugf("SETUP request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil, nil
	}
	if clt.stream == nil {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "you must call DESCRIBE before SETUP",
		}, nil, nil
	}

	trackIDStr := strings.TrimPrefix(strings.TrimPrefix(ctx.Request.URL.Path, clt.path), "/trackID=")
	trackID64, err := strconv.ParseUint(trackIDStr, 10, 32)
	if err != nil {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "invalid track ID",
			Body:          []byte(fmt.Sprintf("invalid track ID: %s", trackIDStr)),
		}, nil, nil
	}
	trackID := int(trackID64)
	if trackID > len(clt.stream.Desc.Medias) {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "track ID out of range",
			Body:          []byte(fmt.Sprintf("track ID out of range: %d", trackID)),
		}, nil, nil
	}
	media := clt.stream.Desc.Medias[trackID]

	url := clt.config.URL
	me.logger.Debugf("Proxying SETUP request to %s", url.String())
	res, err := clt.Setup((*base.URL)(&url), media, 0, 0)
	if err != nil {
		me.logger.WithError(err).Errorf("error proxying SETUP request")
		return wrapError(errGatewayTimeout, err), nil, nil
	}
	return res, clt.stream, nil
}

func (me *server) OnPlay(ctx *gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	me.logger.Debugf("PLAY request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil
	}
	if clt.stream == nil {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "you must call DESCRIBE before PLAY",
		}, nil
	}
	logger := me.logger.WithField("client", clt.path)

	rngStr, found := ctx.Request.Header["Range"]
	if !found {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "Range header missing",
			Body:          []byte("Range header missing"),
		}, nil
	}
	var rng headers.Range
	err = rng.Unmarshal(rngStr)
	if err != nil {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "Range header invalid",
			Body:          []byte(err.Error()),
		}, nil
	}

	url := clt.config.URL
	logger.Debugf("Proxying PLAY request to %s", url.String())
	res, err := clt.Play(&rng)
	if err != nil {
		logger.WithError(err).Errorf("error proxying PLAY request")
		return wrapError(errGatewayTimeout, err), nil
	}
	return res, nil
}

func (me *server) OnSetParameter(ctx *gortsplib.ServerHandlerOnSetParameterCtx) (*base.Response, error) {
	me.logger.Debugf("SET_PARAMETER request %+v", ctx)
	return errNotImplemented, nil
}

func (me *server) OnGetParameter(ctx *gortsplib.ServerHandlerOnGetParameterCtx) (*base.Response, error) {
	me.logger.Debugf("GET_PARAMETER request %+v", ctx)
	return errNotImplemented, nil
}

func (me *server) OnPause(ctx *gortsplib.ServerHandlerOnPauseCtx) (*base.Response, error) {
	me.logger.Debugf("PAUSE request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil
	}

	url := clt.config.URL
	me.logger.Debugf("Proxying PAUSE request to %s", url.String())
	res, err := clt.Pause()
	if err != nil {
		me.logger.WithError(err).Errorf("error proxying PAUSE request")
		return wrapError(errGatewayTimeout, err), nil
	}
	return res, nil
}

func (me *server) OnRecord(ctx *gortsplib.ServerHandlerOnRecordCtx) (*base.Response, error) {
	me.logger.Debugf("RECORD request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil
	}

	url := clt.config.URL
	me.logger.Debugf("Proxying RECORD request to %s", url.String())
	res, err := clt.Record()
	if err != nil {
		me.logger.WithError(err).Errorf("error proxying RECORD request")
		return wrapError(errGatewayTimeout, err), nil
	}
	return res, nil
}

func (me *server) OnAnnounce(ctx *gortsplib.ServerHandlerOnAnnounceCtx) (*base.Response, error) {
	me.logger.Debugf("ANNOUNCE request %+v", ctx)
	clt, err := getOptionalClient(ctx.Conn)
	if err != nil {
		return errNotFound, nil
	}
	if clt.stream == nil {
		return &base.Response{
			StatusCode:    base.StatusBadRequest,
			StatusMessage: "you must call DESCRIBE before ANNOUNCE",
		}, nil
	}

	url := clt.config.URL
	me.logger.Debugf("Proxying ANNOUNCE request to %s", url.String())
	res, err := clt.Announce((*base.URL)(&url), clt.stream.Desc)
	if err != nil {
		me.logger.WithError(err).Errorf("error proxying ANNOUNCE request")
		return wrapError(errGatewayTimeout, err), nil
	}
	return res, nil
}
