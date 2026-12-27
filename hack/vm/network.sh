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

# Sets the network of the client, in the guest of hack/vm/run.sh:
#
#   network.sh lossy|clean
#
# A lossy one loses 2% of the packets each way, and takes 5 ms.

set -e
ip=/sbin/ip
tc=/sbin/tc

case "$1" in
  lossy)
    # the limit is over what is on its way: only the loss drops packets
    netem="netem loss 2% delay 5ms limit 100000"
    # shellcheck disable=SC2086 # split on purpose
    {
      $tc -n client qdisc replace dev c0 root $netem
      $tc -n router qdisc replace dev r0 root $netem
    }
    # splits the merged datagrams (GSO) after tcx saw them, so that they are
    # lost, and counted by the driver wire, one by one
    $ip -n gateway link set veth0 gso_max_segs 1
    ;;
  clean)
    $tc -n client qdisc del dev c0 root
    $tc -n router qdisc del dev r0 root
    $ip -n gateway link set veth0 gso_max_segs 65535
    ;;
esac
