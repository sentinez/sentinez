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

package sznormalize

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNamespace(t *testing.T) {
	tests := []struct {
		name          string
		giveNamespace string
		giveDomain    string
		want          string
	}{
		{"namespace", "abc", "shop.example.com", "abc"},
		{"namespace case", "ABC", "", "abc"},
		{"domain without namespace", "", "Shop.Example.com.",
			"shop.example.com"},
		{"none", "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				Namespace(tt.giveNamespace, tt.giveDomain))
		})
	}
}

func TestUnderEdgeDomain(t *testing.T) {
	tests := []struct {
		name       string
		giveDomain string
		giveBase   string
		want       bool
	}{
		{"namespace domain", "shop.sentinez.test", "sentinez.test", true},
		{"nested", "a.shop.sentinez.test", "sentinez.test", true},
		{"base itself", "sentinez.test", "sentinez.test", true},
		{"case and root dot", "Shop.Sentinez.TEST.", "sentinez.test.", true},
		{"custom domain", "shop.example.com", "sentinez.test", false},
		{"suffix, no dot", "shopsentinez.test", "sentinez.test", false},
		{"no base", "shop.sentinez.test", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want,
				UnderEdgeDomain(tt.giveDomain, tt.giveBase))
		})
	}
}
