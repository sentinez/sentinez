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

package memory

import "github.com/sentinez/pkg/sznormalize"

// Terminates reports whether the edge terminates the TLS of the domain
// serverName: one it has a setting of, not passed through. The handshake
// of any other name (unknown, none, passed through) is refused.
func (m *Memory) Terminates(serverName string) bool {
	st, err := m.Setting().Load(sznormalize.ResourceDomain(serverName))

	return err == nil &&
		st.GetIngress().GetResource().GetTlsMode() != _passthrough
}
