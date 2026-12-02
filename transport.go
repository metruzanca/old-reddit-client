package oldreddit

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

// Request is one outbound HTTP request. Header carries every request header,
// including Cookie and User-Agent.
type Request struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
}

// Response is the raw HTTP response a Transport returns. The client interprets
// the status and body itself.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Transport performs HTTP requests for the client. The zero implementation is
// HTTPTransport, which uses net/http. Supply your own to route requests through
// an existing HTTP stack, instrument them, or obey a shared rate limiter.
type Transport interface {
	Do(ctx context.Context, req Request) (Response, error)
}

// HTTPTransport adapts an *http.Client to a Transport. A nil Client uses a
// client with a 30 second timeout.
type HTTPTransport struct {
	Client *http.Client
}

func (t HTTPTransport) Do(ctx context.Context, req Request) (Response, error) {
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, req.URL, body)
	if err != nil {
		return Response{}, err
	}
	for k, values := range req.Header {
		for _, v := range values {
			httpReq.Header.Add(k, v)
		}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: resp.StatusCode, Header: resp.Header, Body: data}, nil
}
