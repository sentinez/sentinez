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

// Package rooms holds the waiting rooms of the namespaces: the queue of
// each, and the cookie its visitors carry their ticket in.
package rooms

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szqueue"
	"github.com/sentinez/pkg/szsync"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
)

const (
	// CookieName the cookie a visitor carries its ticket in
	CookieName = "sz-room"
	// _keySize the size of the key a room signs its tickets with
	_keySize = 32
)

// Config the setting of a waiting room.
type Config struct {
	Limits szqueue.Limits
	// Message the text of the waiting page
	Message string
	// Refresh how often the waiting page refreshes itself
	Refresh time.Duration
}

// Room the waiting room of a namespace.
type Room struct {
	queue   *szqueue.Queue
	signer  *signer
	message string
	refresh time.Duration
}

// signer signs the tickets of a room under a random key: the tickets of
// another room, of another edge or of a restarted one, are not its own.
type signer struct {
	// macs HMACs under the key, reset before each use
	macs *szsync.Pool[hash.Hash]
}

// Rooms the waiting rooms, by namespace.
type Rooms struct {
	space *szsync.Map[string, *Room]
}

// New returns an empty Rooms.
func New() *Rooms {
	return &Rooms{space: szsync.NewMap[string, *Room]()}
}

// Swap puts the room of c in place of the one of namespace ns, keeping
// the queue and the tickets of the one before; a nil c removes it.
func (rs *Rooms) Swap(ns string, c *Config) {
	if c == nil {
		rs.space.Delete(ns)
		return
	}

	room := &Room{message: c.Message, refresh: c.Refresh}
	if prev, ok := rs.space.Load(ns); ok {
		room.queue, room.signer = prev.queue, prev.signer
		room.queue.SetLimits(c.Limits)
	} else {
		room.queue, room.signer = szqueue.New(c.Limits), newSigner()
	}

	rs.space.Store(ns, room)
}

// Load returns the room of namespace ns, nil when it has none.
func (rs *Rooms) Load(ns string) *Room {
	if rs == nil {
		return nil
	}

	room, _ := rs.space.Load(ns)
	return room
}

// LoadContext returns the room of the namespace of ctx, nil when it has
// none.
func (rs *Rooms) LoadContext(ctx szhttp.Context) *Room {
	return rs.Load(econtext.Extra(ctx).GetNamespace())
}

// Delete removes the room of namespace ns.
func (rs *Rooms) Delete(ns string) {
	rs.space.Delete(ns)
}

// Admit returns the place of the visitor of req at now: by the ticket of
// its cookie, or a new ticket when it carries none of this room; renew
// reports that the ticket is not the one of its cookie.
func (r *Room) Admit(req szhttp.Request, now time.Time,
) (ticket szqueue.Ticket, renew bool) {
	held, ok := r.signer.ticket(req)
	if !ok {
		return r.queue.Enter(now), true
	}

	ticket = r.queue.Visit(held, now)

	return ticket, ticket.Number != held
}

// Cookie returns the cookie carrying ticket, for req.
func (r *Room) Cookie(req szhttp.Request, ticket uint64) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    r.signer.sign(ticket),
		Path:     "/",
		Secure:   req.TLS(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

// Message the text of the waiting page.
func (r *Room) Message() string {
	return r.message
}

// RefreshSeconds how often the waiting page refreshes itself, in
// seconds; at least 1.
func (r *Room) RefreshSeconds() int {
	return max(int(r.refresh/time.Second), 1)
}

// newSigner a signer under a new random key; crypto/rand never fails.
func newSigner() *signer {
	key := make([]byte, _keySize)
	_, _ = rand.Read(key)

	return &signer{macs: szsync.NewPoolCtr(func() *hash.Hash {
		m := hmac.New(sha256.New, key)
		return &m
	})}
}

// ticket the ticket of the cookie of req, if sg signed it.
func (sg *signer) ticket(req szhttp.Request) (uint64, bool) {
	value, ok := szhttp.Cookie(req, CookieName)
	if !ok {
		return 0, false
	}

	num, sig, ok := strings.Cut(value, ".")
	if !ok || len(sig) != hex.EncodedLen(sha256.Size) {
		return 0, false
	}

	ticket, err := strconv.ParseUint(num, 10, 64)
	if err != nil {
		return 0, false
	}

	var sum [sha256.Size]byte
	var want [2 * sha256.Size]byte
	hex.Encode(want[:], sg.mac(sum[:0], ticket))

	return ticket, hmac.Equal(want[:], bytesconv.S2b(sig))
}

// sign the value of the cookie of ticket: the ticket and its MAC.
func (sg *signer) sign(ticket uint64) string {
	var sum [sha256.Size]byte
	buf := append(strconv.AppendUint(nil, ticket, 10), '.')

	return string(hex.AppendEncode(buf, sg.mac(sum[:0], ticket)))
}

// mac appends the MAC of ticket to dst.
func (sg *signer) mac(dst []byte, ticket uint64) []byte {
	m := sg.macs.Get()
	defer sg.macs.Put(m)

	var num [20]byte
	(*m).Reset()
	_, _ = (*m).Write(strconv.AppendUint(num[:0], ticket, 10))

	return (*m).Sum(dst)
}
