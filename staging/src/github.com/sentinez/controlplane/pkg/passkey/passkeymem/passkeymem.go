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

// Package passkeymem keeps the passkey sessions in memory.
package passkeymem

import (
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/sentinez/controlplane/pkg/passkey"
	"github.com/sentinez/pkg/szprefix"
	"github.com/sentinez/pkg/szrand"
	"github.com/sentinez/pkg/szstorage/cache/mem"
)

var _ passkey.Store = (*MemoryStorage)(nil)

// New returns a Store whose entries live for ttl.
func New(ttl time.Duration) *MemoryStorage {
	return &MemoryStorage{
		ttl: ttl,

		// key: token
		sessions: mem.NewDefault[*webauthn.SessionData](),

		// key: token
		registrations: mem.NewDefault[*passkey.Registration](),
	}
}

type MemoryStorage struct {
	ttl           time.Duration
	sessions      *mem.Cache[*webauthn.SessionData]
	registrations *mem.Cache[*passkey.Registration]
}

// SaveRegistration implements Store.
func (s *MemoryStorage) SaveRegistration(token string,
	reg *passkey.Registration) {
	s.registrations.SetWithTTL(token, reg, s.ttl)
}

// TakeRegistration implements Store.
func (s *MemoryStorage) TakeRegistration(
	token string) (*passkey.Registration, bool) {
	reg, ok := s.registrations.Get(token)
	if !ok {
		return nil, false
	}

	s.registrations.Del(token)

	return reg, true
}

// GenSessionId implements Store.
func (s *MemoryStorage) GenSessionId() (string, error) {
	return szrand.NewNanoId(szprefix.Session), nil
}

// DeleteSession implements Store.
func (s *MemoryStorage) DeleteSession(token string) {
	s.sessions.Del(token)
}

// GetSession implements Store.
func (s *MemoryStorage) GetSession(token string) (*webauthn.SessionData, bool) {
	ss, ok := s.sessions.Get(token)
	if !ok {
		return nil, false
	}

	s.SaveSession(token, ss)

	return ss, true
}

// SaveSession implements Store.
func (s *MemoryStorage) SaveSession(token string, ss *webauthn.SessionData) {
	s.sessions.SetWithTTL(token, ss, s.ttl)
}
