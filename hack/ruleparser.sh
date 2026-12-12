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

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen \
    -file deploy/ruleroot/setup.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen \
    -file deploy/ruleroot/default.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen \
    -file deploy/ruleroot/REQUEST-901-INITIALIZATION.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen \
    -file deploy/ruleroot/REQUEST-949-BLOCKING-EVALUATION.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen \
    -file deploy/ruleroot/audit.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen/v4-16-0 \
    -file deploy/ruleroot/v4-16-0/*.conf

szruleparser \
    -out staging/src/github.com/sentinez/core/modules/szmodsec/gen/v4-17-0 \
    -file deploy/ruleroot/v4-17-0/*.conf