#!/bin/sh

# Copyright 2025 Duc-Hung Ho.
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


# LOG_LEVEL: debug, info (default), warn or error
# SZ_EDGE_CERT, SZ_EDGE_KEY: the certificate and key the edge serves when no
# domain has its own, mounted at run time (the image holds none). Passed only
# when both files exist; without them the edge serves only the certificates
# of centraldata.
cert="${SZ_EDGE_CERT:-/etc/sz/ssl/certs/edge.crt}"
key="${SZ_EDGE_KEY:-/etc/sz/ssl/private/edge.key}"

set --
if [ -f "$cert" ] && [ -f "$key" ]; then
    set -- --cert_file "$cert" --cert_key_file "$key"
fi

exec ./sz \
    --log_level "${LOG_LEVEL:-info}" \
    --mode prod \
    --proxy_config ./proxy.yaml \
    --env_file "" \
    --engine quic \
    "$@"
