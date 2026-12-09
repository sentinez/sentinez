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

package cdncache

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCodecRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		give *Entry
	}{
		{"headers and body", &Entry{
			StatusCode: 200,
			Headers: map[string][][]byte{
				"Content-Type": {[]byte("text/css")},
				"Link":         {[]byte("a"), []byte("")},
			},
			Body: []byte("body{}"),
		}},
		{"no header", &Entry{StatusCode: 200, Headers: map[string][][]byte{},
			Body: []byte("x")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decode(encode(tt.give, encodedSize(tt.give)))
			require.NoError(t, err)

			assert.Equal(t, tt.give, got)
		})
	}
}

func TestDecodeFailsOnCorruptEntries(t *testing.T) {
	e := &Entry{StatusCode: 200,
		Headers: map[string][][]byte{"A": {[]byte("b")}}}
	valid := encode(e, encodedSize(e))

	tests := []struct {
		name string
		give []byte
	}{
		{"empty", nil},
		{"other version", append([]byte{_version + 1}, valid[1:]...)},
		{"truncated", valid[:len(valid)-1]},
		{"header count past the end", []byte{_version, 200, 1, 0xff, 0x7f}},
		{"bad varint", []byte{_version, 0xff}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.give)

			assert.ErrorIs(t, err, errCorrupt)
		})
	}
}
