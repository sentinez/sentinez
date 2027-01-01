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

# The image of the sandboxes of szshell, built from the root of the repo:
# make sz.shell.sandbox.image.build

FROM --platform=$BUILDPLATFORM golang:1.27.1-alpine AS builder

WORKDIR /src
# only what szctl is made of: the rest of the repo is large and would
# invalidate the build
COPY go.mod go.sum ./
COPY api/ api/
COPY staging/ staging/
COPY cmd/szctl/ cmd/szctl/

ARG SZ_VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
	-ldflags="-s -w -X github.com/sentinez/core.Version=${SZ_VERSION}" \
	-o /bin/szctl ./cmd/szctl

FROM alpine:3.25

RUN apk add --no-cache bash ca-certificates curl jq less openssl tzdata vim \
	&& adduser -D -u 1000 -s /bin/bash shell

COPY --from=builder /bin/szctl /usr/local/bin/szctl
COPY deploy/shell/scripts/ /usr/local/bin/
COPY deploy/shell/skel/ /etc/skel/

# szshell runs it read-only, but for /tmp and the home, which start empty.
USER 1000:1000
WORKDIR /home/shell
CMD ["sz-shell"]
