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

package perms_test

import (
	"fmt"

	"github.com/sentinez/common/szsecurity/perms"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

func ExampleAllow() {
	sync := &typepb.XMethod{Internal: true}

	fmt.Println("service:", perms.Allow(sync, true))
	fmt.Println("user:", perms.Allow(sync, false))
	// Output:
	// service: <nil>
	// user: access denied: internal services only
}
