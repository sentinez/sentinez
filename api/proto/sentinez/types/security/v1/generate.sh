#!/bin/bash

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

CURRENT_DIR=$(pwd)
GOPATH_DIR=${GOPATH}

if [ -z "$GOPATH_DIR" ]; then
  echo "GOPATH is not set. Please set it before running this script."
  exit 1
fi

if [[ "$CURRENT_DIR" != *"$GOPATH_DIR"* ]]; then
  echo "Current directory ($CURRENT_DIR) does not contain GOPATH ($GOPATH_DIR)."
  exit 1
fi

SENTINEZ_PATH=$GOPATH/src/github.com/sentinez/sentinez
SENTINEZ_GEN_OUT=$GOPATH/src
SENTINEZ_OPENAPI_OUT=$SENTINEZ_PATH/api/docs/v1

protoc \
  -I"$SENTINEZ_PATH"/api/proto \
  -I"$SENTINEZ_PATH"/api/third_party/googleapis \
  -I"$SENTINEZ_PATH"/api/third_party/grpc-gateway \
  -I"$SENTINEZ_PATH"/api/third_party/protovalidate/proto/protovalidate \
  --grpc-gateway_out="$SENTINEZ_GEN_OUT" \
  --go_out="$SENTINEZ_GEN_OUT" \
  --go-grpc_out="$SENTINEZ_GEN_OUT" \
  --validate_out="lang=go,paths=:$SENTINEZ_GEN_OUT" \
  --go-sz_out="$SENTINEZ_GEN_OUT" \
  --go-vtproto_out="$SENTINEZ_GEN_OUT" \
  --go-vtproto_opt=features=marshal+unmarshal+size+pool \
  --go-vtproto_opt=pool=github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1.MatchedRules \
  --go-vtproto_opt=pool=github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1.SecRuleEvent \
  --go-vtproto_opt=pool=github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1.SecRulesetEvent \
  "$(pwd)"/*.proto || exit 1

GEN_DIR="$SENTINEZ_GEN_OUT"/github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1
protoc-go-inject-tag -input="$GEN_DIR"/*.pb.go || exit 1

# The injected tags are longer than the generated ones: realign the
# trailing comments, or the files fail gofmt (make fmt.go.check).
gofmt -w "$GEN_DIR"/*.pb.go
