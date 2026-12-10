// Copyright 2026 Sentinéz Labs.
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

// Package hello keeps what the TLS handshake of a connection found, by
// connection id, until the connection closes: the JA4 fingerprint of its
// client hello and the namespace its server name resolved to.
package hello

import (
	"time"

	"github.com/sentinez/pkg/szstorage/cache/mem"
)

// Hello what the handshake of a connection found.
type Hello struct {
	// JA4 the fingerprint of the client hello.
	JA4 string
	// Namespace the namespace of the server name, "" when none was
	// resolved.
	Namespace string
}

var _hellos = mem.New[Hello](time.Hour*24, time.Hour*24)

// Set stores h under connId.
func Set(connId string, h Hello) {
	_hellos.Set(connId, h)
}

// Get the Hello of connId, zero when none is stored.
func Get(connId string) Hello {
	h, _ := _hellos.Get(connId)

	return h
}

// Delete drops the Hello of connId, the connection closed.
func Delete(connId string) {
	_hellos.Del(connId)
}
