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

# Starts what takes the events of the dataplane to the charts, in the guest of
# hack/vm/run.sh:
#
#   charts.sh kafka    the broker, at 192.168.100.1:9092
#   charts.sh charts   Timescale, then the collector, then the apiserver that
#                      serves the charts, at 127.0.0.1:8080
#
# Kafka and Timescale run from the disks run.sh made of their images.

set -e

# in_image runs a command in the image of disk /dev/$1, mounted at /images/$2;
# what it writes stays in memory.
in_image() {
  disk="$1" root="/images/$2"
  shift 2
  mkdir -p "$root" "$root.lower" "$root.rw"
  mount -t squashfs -o ro "/dev/$disk" "$root.lower"
  mount -t tmpfs rw "$root.rw"
  mkdir "$root.rw/upper" "$root.rw/work"
  mount -t overlay overlay "$root" -o \
    "lowerdir=$root.lower,upperdir=$root.rw/upper,workdir=$root.rw/work"
  chmod 1777 "$root/tmp"
  mount -t proc proc "$root/proc"
  mount -t devtmpfs dev "$root/dev"
  mkdir -p "$root/dev/shm"
  mount -t tmpfs shm "$root/dev/shm"
  exec chroot "$root" "$@"
}

# wait_log waits until file $1 has $2, $3 seconds at most.
wait_log() {
  for _ in $(seq "$3"); do
    grep -q "$2" "$1" 2> /dev/null && return
    sleep 1
  done
  echo "no \"$2\" in $1" >&2
  return 1
}

kafka() {
  in_image vda kafka /usr/bin/env \
    PATH=/opt/java/openjdk/bin:/usr/bin:/bin JAVA_HOME=/opt/java/openjdk \
    KAFKA_HEAP_OPTS="-Xms256m -Xmx256m" KAFKA_JMX_HOSTNAME=127.0.0.1 \
    KAFKA_NODE_ID=1 KAFKA_PROCESS_ROLES=broker,controller \
    KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:9093 \
    KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
    KAFKA_LISTENERS=PLAINTEXT://192.168.100.1:9092,CONTROLLER://127.0.0.1:9093 \
    KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://192.168.100.1:9092 \
    KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=PLAINTEXT:PLAINTEXT,CONTROLLER:PLAINTEXT \
    KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
    KAFKA_AUTO_CREATE_TOPICS_ENABLE=false KAFKA_LOG_DIRS=/tmp/kafka \
    /etc/kafka/docker/run
}

# the database is thrown away: it need not survive a crash
timescale() {
  in_image vdb timescale /usr/bin/env \
    PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin LANG=en_US.utf8 \
    PGDATA=/var/lib/postgresql/data POSTGRES_USER=root \
    POSTGRES_PASSWORD=root POSTGRES_DB=sentinez \
    TS_TUNE_MEMORY=1GB TS_TUNE_NUM_CPUS=2 \
    docker-entrypoint.sh postgres -c jit=off -c fsync=off \
    -c max_wal_size=128MB
}

case "$1" in
  kafka) kafka > /tmp/kafka.log 2>&1 ;;
  charts)
    (timescale > /tmp/timescale.log 2>&1) &
    # it listens on TCP once initialised, not while it is
    wait_log /tmp/timescale.log 'listening on IPv4' 60
    # one after the other: both create the tables
    /app/collector --env_file=/app/charts.env > /tmp/collector.log 2>&1 &
    wait_log /tmp/collector.log 'running on' 120
    SZ_ADDRESS=127.0.0.1:8080 /app/apiserver --env_file=/app/charts.env \
      > /tmp/apiserver.log 2>&1 &
    wait_log /tmp/apiserver.log 'running on' 120
    ;;
esac
