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

# Go modules of the repo, relative to its root. Each is linted and tested in
# its own directory: the root module's ./... does not cover the staged ones.
# Sourced by golint.sh and gotest.sh.
GO_MODULES=(
  .
  api
  staging/src/github.com/sentinez/core
  staging/src/github.com/sentinez/defense
  staging/src/github.com/sentinez/common
  staging/src/github.com/sentinez/controlplane
  staging/src/github.com/sentinez/contrib/pkg
  staging/src/github.com/sentinez/contrib/httphz
  staging/src/github.com/sentinez/tools
  staging/src/github.com/sentinez/bpf
  staging/src/github.com/sentinez/integration
)
