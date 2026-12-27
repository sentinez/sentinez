#!/bin/sh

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

# Starts or restarts the dataplane, in the guest of hack/vm/run.sh:
#
#   dataplane.sh start|restart

pid_file=/tmp/dataplane.pid

if [ "$1" = restart ]; then
  kill "$(cat $pid_file)"
  while kill -0 "$(cat $pid_file)" 2> /dev/null; do sleep 0.2; done
fi

/sbin/ip netns exec gateway /app/dataplane --env_file=/app/dataplane.env \
  >> /tmp/dataplane.log 2>&1 &
echo $! > $pid_file
