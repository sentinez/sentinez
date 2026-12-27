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

# The init of the guest of hack/vm/run.sh:
#
#   client                router              gateway
#   c0 203.0.113.2   <--> r0 .1, ::1
#      198.51.100.2       r1 192.0.2.254 <--> veth0 192.0.2.1  (XDP, tcx)
#      2001:db8:1::2         2001:db8::fe           2001:db8::1
#      2001:db8:2::2      driver wire         edge :443, dataplane
#      driver client                          up0 192.168.100.2
#
# up0 leads to origin0 of the guest itself, with the driver origin :8080.
# network.sh makes the links of the client lose packets. The guest itself also
# has what draws the charts, see charts.sh: Kafka, Timescale, the collector and
# the apiserver.

/bin/busybox --install -s /bin
export PATH=/bin
ip=/sbin/ip # the one of busybox has no netns

mount -t proc proc /proc
mount -t sysfs sys /sys
mount -t devtmpfs dev /dev
ln -s /proc/self/fd /dev/fd
mount -t tmpfs run /run
hostname vm
for module in /modules/*.ko; do
  [ -f "$module" ] && insmod "$module"
done
# no datagram dropped at the socket: the client could not count it
sysctl -q -w net.core.rmem_max=16777216 net.core.wmem_max=16777216

# finish prints the verdict run.sh reads, and stops the guest.
finish() {
  if [ "$1" != PASS ]; then
    echo "--- dataplane"
    grep -v "network: bandwidth" /tmp/dataplane.log | tail -n 30
    echo "--- edge"
    tail -n 30 /tmp/edge.log
    for log in kafka timescale collector apiserver charts; do
      echo "--- $log"
      tail -n 15 /tmp/$log.log
    done
  fi
  echo "vm: $1"
  poweroff -f
}

# wait_for waits until file $1 has $2.
wait_for() {
  for _ in $(seq 60); do
    grep -q "$2" "$1" 2> /dev/null && return
    sleep 1
  done
  echo "vm: no \"$2\" in $1"
  finish FAIL
}

$ip link set lo up

# on a line of its own, after what the BIOS left
printf '\nvm: kernel tests\n'
/app/transp.test -test.v > /tmp/kernel.log 2>&1
status=$?
grep -E '^(--- |PASS|FAIL)' /tmp/kernel.log
if [ $status != 0 ] || grep -q '^--- SKIP' /tmp/kernel.log; then
  cat /tmp/kernel.log
  finish FAIL
fi

for ns in client router gateway; do
  $ip netns add $ns
  $ip -n $ns link set lo up
done
$ip link add c0 netns client type veth peer name r0 netns router
$ip link add r1 netns router type veth peer name veth0 netns gateway
$ip link add origin0 type veth peer name up0 netns gateway
$ip addr add 192.168.100.1/24 dev origin0
$ip link set origin0 up

for addr in "client c0 203.0.113.2/24" "client c0 198.51.100.2/24" \
  "client c0 2001:db8:1::2/64" "client c0 2001:db8:2::2/64" \
  "router r0 203.0.113.1/24" "router r0 198.51.100.1/24" \
  "router r0 2001:db8:1::1/64" "router r0 2001:db8:2::1/64" \
  "router r1 192.0.2.254/24" "router r1 2001:db8::fe/64" \
  "gateway veth0 192.0.2.1/24" "gateway veth0 2001:db8::1/64" \
  "gateway up0 192.168.100.2/24"; do
  # shellcheck disable=SC2086 # split on purpose
  set -- $addr
  # nodad: an IPv6 address is of use at once
  case "$3" in
    *:*) $ip -n "$1" addr add "$3" dev "$2" nodad ;;
    *) $ip -n "$1" addr add "$3" dev "$2" ;;
  esac
  $ip -n "$1" link set "$2" up
done

$ip netns exec router sysctl -q -w net.ipv4.ip_forward=1 \
  net.ipv6.conf.all.forwarding=1
$ip -n client route add default via 203.0.113.1
$ip -n client route add default via 2001:db8:1::1
$ip -n gateway route add default via 192.0.2.254
$ip -n gateway route add default via 2001:db8::fe

$ip netns exec router /app/driver wire r1 &
sh /app/charts.sh kafka &
sh /app/charts.sh charts > /tmp/charts.log 2>&1 &
charts=$!
/app/driver origin 192.168.100.1:8080 &
wait_for /tmp/kafka.log "Kafka Server started"
sh /app/dataplane.sh start
wait_for /tmp/dataplane.log "running on"
$ip netns exec gateway /app/edge --env_file=/app/edge.env \
  --cert_file=/app/edge.crt --cert_key_file=/app/edge.key \
  --proxy_config=/app/proxy.yaml --engine=quic > /tmp/edge.log 2>&1 &
wait_for /tmp/edge.log "running on"

echo "vm: edge and dataplane"
if $ip netns exec client /app/driver client /tmp/dataplane.log 2>&1 \
  && wait $charts && /app/driver charts /tmp/dataplane.log 2>&1; then
  finish PASS
fi
finish FAIL
