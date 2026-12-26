#!/bin/bash

# Copyright 2026 Duc-Hung Ho.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Sets every require of a Sentinéz module, in every go.mod of the repo, to one
# version, before a release (docs/13-release.md, 13.2). The replace directives
# stay: the local build does not change.

set -e
set -o pipefail

if [[ ! "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Usage: $0 <version>"
  echo "Example: $0 v0.0.1"
  exit 1
fi

VERSION=$1

cd "$(dirname "$0")/.."

# shellcheck source=hack/gomodules.sh
source hack/gomodules.sh

for mod in "${GO_MODULES[@]}"; do
  args=()
  while read -r path; do
    args+=("-require=$path@$VERSION")
  done < <(sed -nE \
    's#^(require)?[[:space:]]+(github\.com/sentinez/[^ ]+) v.*#\2#p' \
    "$mod/go.mod")

  if [ ${#args[@]} -gt 0 ]; then
    echo "Updating $mod/go.mod"
    (cd "$mod" && go mod edit "${args[@]}")
  fi
done

# once all are set: each module reads the go.mod of the others
for mod in "${GO_MODULES[@]}"; do
  (cd "$mod" && go mod tidy)
done

echo "Sentinéz modules required at $VERSION."
