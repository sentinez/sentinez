// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package szconfig

import (
	"fmt"
	"strconv"
)

// ParseInt returns value, a whole number of 1 to most set as name, or unset
// when it is empty.
func ParseInt(name, value string, unset, most int) (int, error) {
	if value == "" {
		return unset, nil
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > most {
		return 0, fmt.Errorf("%s: %q: want 1 to %d", name, value, most)
	}

	return n, nil
}
