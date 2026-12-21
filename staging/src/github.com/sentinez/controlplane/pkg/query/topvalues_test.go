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

package query

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRankValues(t *testing.T) {
	got := RankValues([]string{"SELECT 1", "SELECT 2"})

	assert.Equal(t, "SELECT field, value, total FROM ( "+
		"SELECT field, value, total, row_number() OVER ( "+
		"PARTITION BY field ORDER BY total DESC, value ) AS pos "+
		"FROM (SELECT 1 UNION ALL SELECT 2) AS counts "+
		"WHERE field = '' OR value <> '' ) AS ranked "+
		"WHERE pos <= ? ORDER BY field, pos",
		strings.Join(strings.Fields(got), " "))
}
