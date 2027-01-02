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

# Runs the real edge and dataplane in a VM, without root on the host: the
# eBPF programs and the network namespaces stay in the guest.
#
#   hack/vm/run.sh        (make test.vm)
#
# It runs the kernel tests of internal/dmz/dmztransport, then downloads through
# the edge (hack/vm/driver) and compares what the client counted with what the
# dataplane did, also when the client moves to another network. On a network
# that loses packets, it is compared with those seen next to the dataplane.
# Last, it reads the charts of the console, what the dataplane counted having
# gone through Kafka, the collector and Timescale. Exits with 1 when one
# differs. Takes about three minutes, 4 GB of memory and no network but to
# fetch the kernel and the images.
#
# Needs Linux on amd64 with /dev/kvm, qemu-system-x86_64, a static busybox
# (busybox-static), iproute2, cpio, zstd, openssl, squashfs-tools and docker,
# only to read the images of deploy/docker/docker-compose.yaml. The guest runs a kernel
# of the host, 6.6 or later, with its modules:
#
#   SZ_VM_RELEASE  its release (default: uname -r)
#   SZ_VM_KERNEL   its vmlinuz (default: the one of /boot; when only root
#                  reads it, as on Ubuntu, the package is downloaded with apt)

set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"
release="${SZ_VM_RELEASE:-$(uname -r)}"
cache="${XDG_CACHE_HOME:-$HOME/.cache}/sentinez-vm"

for tool in qemu-system-x86_64 busybox ip tc cpio zstd openssl mksquashfs \
  docker go; do
  command -v "$tool" > /dev/null || { echo "vm: $tool not found" >&2; exit 1; }
done
[ -w /dev/kvm ] || { echo "vm: /dev/kvm is not writable" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
guest="$work/guest"

# find_kernel prints the path of a vmlinuz of $release this user reads.
find_kernel() {
  local kernel="${SZ_VM_KERNEL:-/boot/vmlinuz-$release}"
  if [ -r "$kernel" ] || [ -n "${SZ_VM_KERNEL:-}" ]; then
    echo "$kernel"
    return
  fi

  kernel="$cache/vmlinuz-$release"
  if [ ! -f "$kernel" ]; then
    echo "vm: downloading the kernel $release" >&2
    mkdir -p "$cache" "$work/deb"
    (cd "$work/deb" && apt-get download "linux-image-$release" >&2)
    dpkg-deb -x "$work"/deb/*.deb "$work/deb/x"
    cp "$work/deb/x/boot/vmlinuz-$release" "$kernel"
  fi
  echo "$kernel"
}

# image_disk prints the path of a disk with the files of image $1, in the
# version of the docker compose of the repo.
image_disk() {
  local image id disk container
  image="$(sed -n "s|^ *image: \($1:.*\)|\1|p" \
    "$root/deploy/docker/docker-compose.yaml" | head -n 1)"
  docker image inspect "$image" > /dev/null 2>&1 \
    || docker pull "$image" >&2
  id="$(docker image inspect -f '{{.Id}}' "$image")"
  id="${id#sha256:}"
  disk="$cache/$(basename "$1")-${id:0:12}.squashfs"

  if [ ! -f "$disk" ]; then
    echo "vm: making a disk of $image" >&2
    mkdir -p "$cache" "$work/image"
    container="$(docker create "$image")"
    # but the upgrades of timescaledb, and the compiler of the queries
    docker export "$container" | tar -xp -C "$work/image" \
      --exclude='dev/*' --exclude='libLLVM*' \
      --exclude='timescaledb--*--*.sql'
    docker rm "$container" > /dev/null
    chmod -R u+rwX "$work/image"
    mksquashfs "$work/image" "$disk.part" -all-root -comp zstd \
      -processors 4 -quiet -no-progress >&2
    mv "$disk.part" "$disk"
    rm -rf "$work/image"
  fi
  echo "$disk"
}

build() {
  echo "vm: building"
  cd "$root"
  export CGO_ENABLED=0
  go build -trimpath -ldflags="-s -w" -o "$guest/app/edge" ./cmd/szedge/v1
  go build -trimpath -ldflags="-s -w" -o "$guest/app/dataplane" \
    ./cmd/szdataplane/v1
  go build -trimpath -ldflags="-s -w" -o "$guest/app/driver" ./hack/vm/driver
  go build -trimpath -ldflags="-s -w" -o "$guest/app/collector" \
    ./cmd/szcollector/v1
  go build -trimpath -ldflags="-s -w" -o "$guest/app/apiserver" \
    ./cmd/szapiserver
  go test -c -o "$guest/app/transp.test" ./internal/dmz/dmztransport
  (cd staging/src/github.com/sentinez/tools \
    && go build -o "$work/szservicetoken" ./cmd/szservicetoken)
}

# add_program copies program $1 of the host and its libraries.
add_program() {
  local lib path
  path="$(command -v "$1")"
  cp -L "$path" "$guest/sbin/$1"
  for lib in $(ldd "$path" | grep -o '/[^ ]*'); do
    mkdir -p "$guest$(dirname "$lib")"
    cp -L "$lib" "$guest$lib"
  done
}

# add_module copies kernel module $1; none when it is built in.
add_module() {
  local module
  module="$(find "/lib/modules/$release/kernel" -name "$1.ko*")"
  case "$module" in
    *.zst) zstd -qdc "$module" > "$guest/modules/$1.ko" ;;
    *.xz) xz -dc "$module" > "$guest/modules/$1.ko" ;;
    *.ko) cp "$module" "$guest/modules/$1.ko" ;;
  esac
}

add_system() {
  cp "$(command -v busybox)" "$guest/bin/busybox"
  ln -s busybox "$guest/bin/sh"
  add_program ip
  add_program tc
  add_module veth
  add_module sch_netem
  add_module overlay
}

# add_config writes the settings of both services, with a key and a
# certificate of this run only.
add_config() {
  local key token
  key="$(openssl rand -base64 32)"
  token="$(SZ_SERVICE_KEY="$key" "$work/szservicetoken" -name edge -ttl 1h)"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -keyout "$guest/app/edge.key" -out "$guest/app/edge.crt" -days 1 \
    -subj /CN=shop.test -addext subjectAltName=DNS:shop.test 2> /dev/null

  cat > "$guest/app/dataplane.env" << ENV
SZ_ADDRESS=127.0.0.1:9001
SZ_DATAPLANE_INTERFACE=veth0
SZ_DATAPLANE_EDGE_PORT=443
SZ_SERVICE_KEY=$key
SZ_KAFKA_URI=kafka://192.168.100.1:9092
ENV
  cat > "$guest/app/edge.env" << ENV
SZ_ADDRESS=:443
SZ_ZONE=SGN
SZ_DATAPLANE_URI=http://127.0.0.1:9001
SZ_SERVICE_TOKEN=$token
ENV
  cat > "$guest/app/charts.env" << ENV
SZ_KAFKA_URI=kafka://192.168.100.1:9092
SZ_POSTGRES_URI=postgres://root:root@127.0.0.1:5432/sentinez?sslmode=disable
SZ_TIMESCALE_URI=postgres://root:root@127.0.0.1:5432/sentinez?sslmode=disable
SZ_SECRET_KEY=$(openssl rand -base64 32)
SZ_DATA_KEY=$(openssl rand -base64 32)
SZ_HOSTNAME=localhost
SZ_CLIENT_ORIGIN=http://localhost:3000
SZ_ADMIN_USERNAME=admin
SZ_ADMIN_EMAIL=admin@example.com
SZ_ADMIN_PASSWORD=adminadmin
ENV
  cp "$here"/{proxy.yaml,charts.sh,dataplane.sh,network.sh,wait.sh} \
    "$guest/app/"
  install -m 755 "$here/init.sh" "$guest/init"
}

mkdir -p "$guest"/{app,bin,images,sbin,dev,modules,proc,run,sys,tmp}
kernel="$(find_kernel)"
kafka="$(image_disk apache/kafka)"
timescale="$(image_disk timescale/timescaledb)"
build
add_system
add_config
(cd "$guest" && find . | cpio -o -H newc --quiet | gzip -1) > "$work/initrd"

echo "vm: running Linux $release"
timeout 420 qemu-system-x86_64 -enable-kvm -cpu host -smp 6 -m 4000 \
  -drive "file=$kafka,format=raw,if=virtio,readonly=on" \
  -drive "file=$timescale,format=raw,if=virtio,readonly=on" \
  -nographic -no-reboot -nic none -kernel "$kernel" -initrd "$work/initrd" \
  -append "console=ttyS0 quiet panic=-1 rdinit=/init" < /dev/null \
  | tr -d '\r' | tee "$work/console" | sed -un '/^vm: /,/^vm: \(PASS\|FAIL\)$/p'

# the exit code of the guest does not reach the host
grep -q '^vm: PASS$' "$work/console" || { echo "vm: FAILED" >&2; exit 1; }
