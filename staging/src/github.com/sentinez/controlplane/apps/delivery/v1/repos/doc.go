// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package deliveryrepos declares what the business logic needs of the
// storage of the traffic, CDN and waiting room rules; it imports no
// database, the packages below it implement it. A call given the context
// of a dbx.Transactor joins its transaction. A row that does not exist is
// szerror.ErrNotFound.
package deliveryrepos
