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

// Namespace of host, a domain the edge serves: the first label of its
// internal domain <namespace>.<SZ_EDGE_DOMAIN> when a resource holds it,
// else the namespace of the loaded setting whose custom domain it is.
func (m *Memory) Namespace(host string) (string, bool) {
	return m.hosts.namespace(host)
}

// Terminates the namespace of the domain serverName, when the edge
// terminates its TLS: a namespace it has a setting of, not passed
// through. The handshake of any other name (unknown, none, passed
// through) is refused; the requests of the others take the namespace.
func (m *Memory) Terminates(serverName string) (string, bool) {
	ns, ok := m.Namespace(serverName)
	if !ok {
		return "", false
	}

	st, err := m.Setting().Load(ns)
	if err != nil ||
		st.GetIngress().GetResource().GetTlsMode() == _passthrough {
		return "", false
	}

	return ns, true
}
