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

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// _size what a download carries, long enough to move in the middle.
	_size = 40 << 20
	// _flush how long the last bytes may take to be in an event: the period
	// of the dataplane is 10s.
	_flush = 12 * time.Second
	_poll  = 200 * time.Millisecond
)

// traffic the IP packets of a client, in from it and out to it.
type traffic struct {
	BytesIn    int64 `json:"bytes_in"`
	BytesOut   int64 `json:"bytes_out"`
	PacketsIn  int64 `json:"packets_in"`
	PacketsOut int64 `json:"packets_out"`
}

func (t traffic) plus(o traffic, sign int64) traffic {
	return traffic{
		BytesIn:    t.BytesIn + sign*o.BytesIn,
		BytesOut:   t.BytesOut + sign*o.BytesOut,
		PacketsIn:  t.PacketsIn + sign*o.PacketsIn,
		PacketsOut: t.PacketsOut + sign*o.PacketsOut,
	}
}

// eventLog the path of the log of the dataplane, which has its events when
// there is no Kafka.
type eventLog string

// sum of the events of protocol so far.
func (l eventLog) sum(protocol string) (traffic, error) {
	file, err := os.Open(string(l))
	if err != nil {
		return traffic{}, err
	}
	defer func() { _ = file.Close() }()

	var total traffic
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if !strings.Contains(lines.Text(), "LOG_TYPE_BANDWIDTH") {
			continue
		}

		var entry struct {
			Event struct {
				traffic
				Protocol string `json:"protocol"`
			} `json:"event"`
		}
		if err := json.Unmarshal(lines.Bytes(), &entry); err != nil {
			return traffic{}, fmt.Errorf("event: %w", err)
		}

		if entry.Event.Protocol == protocol {
			total = total.plus(entry.Event.traffic, 1)
		}
	}

	return total, lines.Err()
}

// check is a download, and what the dataplane may count beside it.
type check struct {
	name     string
	protocol string
	// slack how many bytes both counts may differ by, each way
	slack int64
	// headers of each packet, that carry does not count
	headers int64
	// prepare, unless nil, runs before anything is counted
	prepare func() error
	// carry makes the traffic and returns what the client counted
	carry func() (traffic, error)
}

// checkAll runs every check, one after the other: the events tell no
// connection from another.
func checkAll(log eventLog) error {
	restarted := restartedSession{path: _ipv4}

	checks := []check{
		{name: "quic, one network", protocol: "quic", carry: _ipv4.stay},
		{name: "quic, moves, stays open", protocol: "quic",
			carry: _ipv4.moveTwice},
		{name: "quic, moves, closes at once", protocol: "quic",
			carry: _ipv4.moveAndClose},
		// what goes between the start of the dataplane and the first
		// count of the client: a few pings
		{name: "quic, moves, dataplane restarts", protocol: "quic",
			slack: 2000, prepare: restarted.open, carry: restarted.carry},
		{name: "quic, ipv6, moves, stays open", protocol: "quic",
			carry: _ipv6.moveTwice},
		{name: "quic, ipv6, moves, closes at once", protocol: "quic",
			carry: _ipv6.moveAndClose},
		// IPv4, TCP and its timestamps; the SYN has more options
		{name: "tcp, http/2", protocol: "tcp", headers: 20 + 20 + 12,
			slack: 200, carry: overTCP},
	}

	var errs []error
	for _, c := range checks {
		if err := c.run(log); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.name, err))
		}
	}

	return errors.Join(errs...)
}

func (c check) run(log eventLog) error {
	if c.prepare != nil {
		if err := c.prepare(); err != nil {
			return err
		}
	}

	before, err := log.sum(c.protocol)
	if err != nil {
		return err
	}

	want, err := c.carry()
	if err != nil {
		return err
	}

	in, out, err := c.compare(log, before, want)
	if err != nil {
		return err
	}

	fmt.Printf("%-34s client %9d in %9d out, dataplane %+d in %+d out\n",
		c.name, want.BytesIn, want.BytesOut, in, out)

	if !c.matches(in, out) {
		return fmt.Errorf("the dataplane counted %+d bytes in, %+d out",
			in, out)
	}

	return nil
}

// compare returns how many bytes more than want the dataplane counted since
// before, as soon as they match, else after _flush. What it would count too
// much later is in the next check.
func (c check) compare(log eventLog, before, want traffic) (in, out int64,
	err error) {
	for end := time.Now().Add(_flush); ; time.Sleep(_poll) {
		after, err := log.sum(c.protocol)
		if err != nil {
			return 0, 0, err
		}

		got := after.plus(before, -1)
		in = got.BytesIn - c.headers*got.PacketsIn - want.BytesIn
		out = got.BytesOut - c.headers*got.PacketsOut - want.BytesOut

		if c.matches(in, out) || time.Now().After(end) {
			return in, out, nil
		}
	}
}

func (c check) matches(in, out int64) bool {
	return max(in, -in, out, -out) <= c.slack
}

// restartDataplane returns once the new one runs and the edge, which calls
// again after 1, 2 then 4 seconds, told it the open connections.
func restartDataplane() error {
	out, err := exec.Command("/bin/sh", "/app/dataplane.sh",
		"restart").CombinedOutput()
	if err != nil {
		return fmt.Errorf("restart: %w: %s", err, out)
	}

	time.Sleep(9 * time.Second)

	return nil
}
