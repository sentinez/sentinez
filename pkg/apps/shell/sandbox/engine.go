// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	_dockerSocket = "/var/run/docker.sock"
	// _apiVersion the first one whose networks may be isolated from the
	// host, Docker 28.
	_apiVersion = "v1.48"
	// _maxErrorBytes the most read of the body of an error.
	_maxErrorBytes = 4 << 10
	// _idleTimeout how long a connection is kept between two calls.
	_idleTimeout = 90 * time.Second
)

// engine calls the API of the Docker Engine over its socket: the few calls
// the sandboxes need.
type engine struct {
	http *http.Client
}

func newEngine() *engine {
	return &engine{http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn,
			error) {
			return dial(ctx)
		},
		IdleConnTimeout: _idleTimeout,
	}}}
}

func dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer

	return d.DialContext(ctx, "unix", _dockerSocket)
}

// engineError an answer of the engine other than a success.
type engineError struct {
	status  int
	message string
}

func (e *engineError) Error() string {
	return fmt.Sprintf("docker: %d: %s", e.status, e.message)
}

// isGone reports whether err says that what was asked for does not exist.
func isGone(err error) bool {
	var failed *engineError

	return errors.As(err, &failed) && failed.status == http.StatusNotFound
}

func newRequest(ctx context.Context, method, path string, query url.Values,
	body any) (*http.Request, error) {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}

	target := url.URL{Scheme: "http", Host: "docker",
		Path: "/" + _apiVersion + path, RawQuery: query.Encode()}

	req, err := http.NewRequestWithContext(ctx, method, target.String(),
		bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	return req, nil
}

// call calls the engine with body and reads its answer into out, unless
// nil.
func (e *engine) call(ctx context.Context, method, path string,
	query url.Values, body, out any) error {
	req, err := newRequest(ctx, method, path, query, body)
	if err != nil {
		return err
	}

	resp, err := e.http.Do(req)
	if err != nil {
		return fmt.Errorf("docker: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusBadRequest {
		return errorOf(resp)
	}

	if out == nil {
		return nil
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// remove deletes path; what is gone already is no error.
func (e *engine) remove(ctx context.Context, path string,
	query url.Values) error {
	err := e.call(ctx, http.MethodDelete, path, query, nil, nil)
	if isGone(err) {
		return nil
	}

	return err
}

func errorOf(resp *http.Response) error {
	var body struct{ Message string }
	_ = json.NewDecoder(io.LimitReader(resp.Body, _maxErrorBytes)).
		Decode(&body)

	return &engineError{status: resp.StatusCode, message: body.Message}
}

// attach opens the terminal of a container: the connection of the call,
// which the engine turns into it.
func (e *engine) attach(ctx context.Context, id string) (*stream, error) {
	query := url.Values{"stream": {"1"}, "stdin": {"1"}, "stdout": {"1"},
		"stderr": {"1"}}
	req, err := newRequest(ctx, http.MethodPost,
		"/containers/"+id+"/attach", query, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "tcp")

	conn, err := dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("docker: %w", err)
	}

	s, err := upgrade(ctx, conn, req)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	return s, nil
}

// upgrade sends req on conn and returns the stream that follows its answer.
func upgrade(ctx context.Context, conn net.Conn,
	req *http.Request) (*stream, error) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if err := req.Write(conn); err != nil {
		return nil, fmt.Errorf("docker: attach: %w", err)
	}

	r := bufio.NewReader(conn)
	resp, err := http.ReadResponse(r, req)
	if err != nil {
		return nil, fmt.Errorf("docker: attach: %w", err)
	}

	if resp.StatusCode != http.StatusSwitchingProtocols {
		defer func() { _ = resp.Body.Close() }()
		return nil, errorOf(resp)
	}

	return &stream{Conn: conn, r: r}, nil
}

// stream a connection whose first bytes are in a buffer.
type stream struct {
	net.Conn
	r *bufio.Reader
}

func (s *stream) Read(p []byte) (int, error) { return s.r.Read(p) }
