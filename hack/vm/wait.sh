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

# Sourced by the scripts of the guest of hack/vm/run.sh.

# wait_log waits until file $1 has $2, $3 seconds at most.
wait_log() {
  for _ in $(seq "$3"); do
    grep -q "$2" "$1" 2> /dev/null && return
    sleep 1
  done
  echo "no \"$2\" in $1" >&2
  return 1
}
