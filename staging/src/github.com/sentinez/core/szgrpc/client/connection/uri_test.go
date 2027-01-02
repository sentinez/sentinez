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

package connection

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTLS_ForURI(t *testing.T) {
	files := TLS{CAFile: "ca", CertFile: "cert", KeyFile: "key"}

	tests := []struct {
		name      string
		giveURI   string
		giveFiles TLS
		wantTLS   TLS
		wantErr   bool
	}{
		{name: "plaintext", giveURI: "http://dp:9001", giveFiles: files},
		{name: "tls", giveURI: "https://dp:9001", giveFiles: files,
			wantTLS: files},
		{name: "tls without files", giveURI: "https://dp:9001",
			wantErr: true},
		{name: "another scheme", giveURI: "kafka://dp:9001", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, got, err := tt.giveFiles.ForURI(tt.giveURI)

			require.Equal(t, tt.wantErr, err != nil, "%v", err)
			assert.Equal(t, tt.wantTLS, got)
			if !tt.wantErr {
				assert.Equal(t, "dp:9001", host)
			}
		})
	}
}
