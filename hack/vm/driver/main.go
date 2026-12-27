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

// Command driver is both ends of the traffic of hack/vm/run.sh: the origin,
// a client that checks the dataplane counted what it carried, and a counter
// of the packets in between.
//
//	driver origin <address>
//	driver wire <interface>
//	driver charts <log of the dataplane>
//	driver client <log of the dataplane>
package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "driver:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: driver origin|wire|client|charts <arg>")
	}

	switch args[0] {
	case "origin":
		return serveOrigin(args[1])
	case "wire":
		return serveWire(args[1])
	case "client":
		return checkAll(eventLog(args[1]))
	case "charts":
		return checkCharts(eventLog(args[1]))
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

// serveOrigin answers /bytes?n= with n bytes.
func serveOrigin(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/bytes", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(n))

		buf := make([]byte, 32<<10)
		for ; n > 0; n -= len(buf) {
			if _, err := w.Write(buf[:min(n, len(buf))]); err != nil {
				return // the client left
			}
		}
	})

	srv := &http.Server{Addr: addr, Handler: mux,
		ReadHeaderTimeout: 10 * time.Second}

	return srv.ListenAndServe()
}
