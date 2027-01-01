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

// Package identity names the services of the internal mTLS. A name is the
// CN of the certificate of the service (make sz.<service>.cert), the name
// its peers verify that certificate by, and the name of its service token
// (szservicetoken -name).
package identity

const (
	// Analytic is the analytic service.
	Analytic = "sentinez.apps.analytic"
	// Comms is the comms service.
	Comms = "sentinez.apps.comms"
	// Greeter is the greeter service.
	Greeter = "sentinez.apps.greeter"
	// IAM is the identity access management service.
	IAM = "sentinez.apps.iam"
	// Security is the security service.
	Security = "sentinez.apps.security"
	// Delivery is the delivery service: the traffic rules of the resources.
	Delivery = "sentinez.apps.delivery"
	// Platform is the platform service: the tenants, their resources, members
	// and CA certificates.
	Platform = "sentinez.apps.platform"
	// CentralData is centraldata, the server the edges follow.
	CentralData = "sentinez.apps.centraldata"
	// Edge is an edge; the edges of a cluster share it.
	Edge = "sentinez.dmz.edge"
	// Dataplane is the dataplane in front of an edge.
	Dataplane = "sentinez.dmz.dataplane"
	// Ctl is szctl, which manages the settings of the edges.
	Ctl = "sentinez.szctl"
	// APIServer is the API server, which opens the shells of the console.
	APIServer = "sentinez.apps.apiserver"
	// Shell is szshell, which reads an edge for the shells of the console.
	Shell = "sentinez.apps.shell"
)
