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

# The image of szshell, built from the root of the repo:
# make sz.shell.image.build. The one of the sandboxes is deploy/shell.

FROM --platform=$BUILDPLATFORM golang:1.27.1-alpine AS builder

WORKDIR /src
# only what szshell imports: the rest of the repo is large and would
# invalidate the build
COPY go.mod go.sum ./
COPY api/ api/
COPY staging/ staging/
COPY internal/defaults/ internal/defaults/
COPY pkg/appconfig/ pkg/appconfig/
COPY pkg/apps/shell/ pkg/apps/shell/
COPY pkg/interceptor/ pkg/interceptor/
COPY pkg/network/ pkg/network/
COPY cmd/szshell/v1/main.go cmd/szshell/v1/

ARG SZ_VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
	-ldflags="-s -w -X github.com/sentinez/core.Version=${SZ_VERSION}" \
	-o /bin/szshell ./cmd/szshell/v1

FROM alpine:3.25

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /bin/szshell /usr/local/bin/szshell

# root: it uses the socket of Docker, which is root on the host anyway. No
# .env in the image: the env comes from the container.
CMD ["szshell", "--env_file="]
