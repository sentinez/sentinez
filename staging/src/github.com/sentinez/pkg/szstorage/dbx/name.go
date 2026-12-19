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

package dbx

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sentinez/pkg/szdef/szcode"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _nameRe the table names of an env: lowercase words, those after the
// first may hold digits, e.g. the suffix of a view, _30m.
var _nameRe = regexp.MustCompile(
	`^(dev|sandbox|prod)_sentinez_[a-z]+(_[a-z0-9]+)*$`)

// QualifiedTable the name of the relation name in the env of conf:
// <env>_sentinez_<name>, the dots of name made underscores; an error when
// it is not a safe table name.
func QualifiedTable(conf *settingpb.Config, name Table) (Table, error) {
	full := fmt.Sprintf("%s.%s.%s",
		conf.GetFlag().GetEnvMode(), szcode.BaseName, name)

	table := Table(strings.ReplaceAll(full, ".", "_"))
	if !_nameRe.MatchString(table.String()) {
		return "", fmt.Errorf("invalid table name: %s", table)
	}

	return table, nil
}
