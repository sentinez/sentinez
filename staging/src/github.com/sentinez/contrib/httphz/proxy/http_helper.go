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

package proxyhz

import (
	"bytes"
	"fmt"
	"strings"
	"unsafe"

	"github.com/cloudwego/hertz/pkg/protocol"
)

func b2s(b []byte) string {
	return *(*string)(unsafe.Pointer(&b))
}

// JoinURLPath the URI of req on target: its path is the one the client
// sent, escaped (PathOriginal), so an escape such as %2F stays one.
//
// nolint:funlen
func JoinURLPath(req *protocol.Request, target string) (path []byte) {
	reqPath := req.URI().PathOriginal()
	aslash := len(reqPath) > 0 && reqPath[0] == '/'
	var bslash bool
	if strings.HasPrefix(target, "http") {
		// absolute path
		bslash = strings.HasSuffix(target, "/")
	} else {
		// default redirect to local
		bslash = strings.HasPrefix(target, "/")
		if bslash {
			target = fmt.Sprintf("%s%s", req.Host(), target)
		} else {
			target = fmt.Sprintf("%s/%s", req.Host(), target)
		}
		bslash = strings.HasSuffix(target, "/")
	}

	targetQuery := strings.Split(target, "?")
	var buffer bytes.Buffer
	buffer.WriteString(targetQuery[0])
	switch {
	case aslash && bslash:
		buffer.Write(reqPath[1:])
	case !aslash && !bslash:
		buffer.Write([]byte{'/'})
		buffer.Write(reqPath)
	default:
		buffer.Write(reqPath)
	}
	if len(targetQuery) > 1 {
		buffer.Write([]byte{'?'})
		buffer.WriteString(targetQuery[1])
	}
	if len(req.QueryString()) > 0 {
		if len(targetQuery) == 1 {
			buffer.Write([]byte{'?'})
		} else {
			buffer.Write([]byte{'&'})
		}
		buffer.Write(req.QueryString())
	}
	return buffer.Bytes()
}
