// Copyright 2025 Duc-Hung Ho.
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

package apiserverhdl

import (
	"fmt"
	"net"
	"net/http"

	"github.com/sentinez/common/szcolor"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/sentinez/api/proto/sentinez/apps/apiserver/v1"
	commonpb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/pools/ingress"
)

// Logging logs every request as an ingress event, and debug-logs the ones
// answered with an error status. The request body is never read nor logged:
// it may carry passwords (/iam/login) or passkey payloads.
func Logging(h http.Handler) http.Handler {
	logging := szlog.NewLogCloser(
		apiserver.GetMetaApiserverServiceKey(),
		commonpb.LogType_LOG_TYPE_HTTP_INGRESS,
		szlog.LevelInfo,
	)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, statusCode: http.StatusOK}
		h.ServeHTTP(sw, r)

		if sw.statusCode >= http.StatusBadRequest {
			szlog.Debugf("%v", failedRequest{
				method: r.Method,
				path:   r.URL.Path,
				status: sw.statusCode,
			})
		}

		event := ingress.Acquire()

		event.Scheme = r.URL.Scheme
		event.Host = r.Host
		event.Path = r.URL.Path
		event.Method = r.Method
		event.Status = int32(sw.statusCode)
		event.RemoteAddress = remoteIP(r)
		event.Protocol = r.Proto
		event.Queries = r.URL.RawQuery
		event.UserAgent = r.UserAgent()
		event.ContentType = r.Header.Get(httpconst.HeaderContentType)

		logging.Info("allow http request", event, event)
	})
}

// remoteIP the address of the client, without its port.
func remoteIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return ip
}

// statusWriter records the status code written to the response.
type statusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap returns the original http.ResponseWriter, so that
// http.ResponseController reaches its Flush and Push.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// failedRequest a request answered with an error status, colored only when
// it is formatted.
type failedRequest struct {
	method, path string
	status       int
}

func (f failedRequest) String() string {
	return fmt.Sprintf("%s %s code=%s", szcolor.Blue.Add(f.method),
		szcolor.Green.Add(f.path), szcolor.Status(f.status))
}
