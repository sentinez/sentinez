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

package szgrpc

type Option struct {
	consul  bool
	address string
	// advertise the address registered in consul, "" for address
	advertise string
}

type ServerOption func(*Option)

func WithDiscorvery(enable bool) ServerOption {
	return func(o *Option) {
		o.consul = enable
	}
}

// WithAddress sets the address the server listens on, overriding
// SZ_ADDRESS.
func WithAddress(addr string) ServerOption {
	return func(o *Option) {
		o.address = addr
	}
}

// WithAdvertise registers the service in consul under addr, where the others
// reach it, in place of the address it listens on, which may be 0.0.0.0. ""
// changes nothing.
func WithAdvertise(addr string) ServerOption {
	return func(o *Option) {
		o.advertise = addr
		o.consul = o.consul || addr != ""
	}
}
