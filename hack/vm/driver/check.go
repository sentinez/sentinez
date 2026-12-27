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
	// _flush how long the last bytes may take to be in an event: the period
	// of the dataplane is 10s, and the edge may be told late of a move.
	_flush = 20 * time.Second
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

// eventLog the path of the log of the dataplane, which has the events it
// sends to Kafka.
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
	// wire compares with what went by the dataplane, more than what the
	// client counts: that of TCP does not see the packets sent again
	wire bool
	// lossy the network of the client loses packets, for a check of wire
	lossy bool
	// slack how many bytes both counts may differ by, each way
	slack int64
	// headers of each packet, that carry does not count
	headers int64
	// carry makes the traffic and returns what the client counted
	carry func() (traffic, error)
}

// _restartSlack what goes while no dataplane runs: a few pings.
const _restartSlack = 2000

// checks to run, one after the other: the events tell no connection from
// another. Those with a slack are the last of their protocol, for what they
// leave would be in the next.
func checks() []check {
	return []check{
		{name: "quic, one network", protocol: "quic", carry: _ipv4.stay},
		{name: "quic, moves, stays open", protocol: "quic",
			carry: _ipv4.moveTwice},
		{name: "quic, moves, closes at once", protocol: "quic",
			carry: _ipv4.moveAndClose},
		{name: "quic, ipv6, moves, stays open", protocol: "quic",
			carry: _ipv6.moveTwice},
		{name: "quic, ipv6, moves, closes at once", protocol: "quic",
			carry: _ipv6.moveAndClose},
		{name: "quic, lossy, moves, stays open", protocol: "quic",
			wire: true, lossy: true, carry: _lossy.moveTwice},
		{name: "quic, moves, dataplane restarts", protocol: "quic",
			slack: _restartSlack, carry: _ipv4.restart},
		{name: "quic, ipv6, dataplane restarts", protocol: "quic",
			slack: _restartSlack, carry: _ipv6.restart},
		{name: "tcp, lossy, http/2", protocol: "tcp",
			headers: _lossy.tcpHeaders(), wire: true, lossy: true,
			carry: _lossy.overTCP},
		{name: "tcp, http/2", protocol: "tcp",
			headers: _ipv4.tcpHeaders(), wire: true,
			carry: _ipv4.overTCP},
		{name: "tcp, ipv6, http/2", protocol: "tcp",
			headers: _ipv6.tcpHeaders(), wire: true,
			carry: _ipv6.overTCP},
	}
}

func checkAll(log eventLog) error {
	var errs []error
	for _, c := range checks() {
		if err := c.run(log); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.name, err))
		}
	}

	return errors.Join(errs...)
}

func (c check) run(log eventLog) error {
	before, err := log.sum(c.protocol)
	if err != nil {
		return err
	}

	carry := c.carryClient
	if c.wire {
		carry = c.carryWire
	}

	want, err := carry()
	if err != nil {
		return err
	}

	in, out, err := c.compare(log, before, want)
	if err != nil {
		return err
	}

	fmt.Printf("%-34s dataplane %+d in %+d out\n", "", in, out)

	if !c.matches(in, out) {
		return fmt.Errorf("the dataplane counted %+d bytes in, %+d out",
			in, out)
	}

	return nil
}

// expected returns what the dataplane has to count.
type expected func() (traffic, error)

// carryClient expects what the client counted.
func (c check) carryClient() (expected, error) {
	client, err := c.carry()
	fmt.Printf("%-34s client %d in %d out\n", c.name, client.BytesIn,
		client.BytesOut)

	return func() (traffic, error) { return client, nil }, err
}

// carryWire expects what the wire counted.
func (c check) carryWire() (expected, error) {
	before, err := readWire(c.protocol)
	if err != nil {
		return nil, err
	}

	client, err := c.carryOver()
	if err != nil {
		return nil, err
	}

	wire := func() (traffic, error) {
		now, err := readWire(c.protocol)
		return now.plus(before, -1), err
	}

	seen, err := wire()
	if err != nil {
		return nil, err
	}

	more := seen.BytesOut - client.withHeaders(c.headers, seen).BytesOut
	fmt.Printf("%-34s wire %d in %d out, %d more than the client got\n",
		c.name, seen.BytesIn, seen.BytesOut, more)

	// 2% of them are lost, give or take
	if c.lossy && more < seen.BytesOut/200 {
		return nil, errors.New("the network lost next to nothing")
	}

	if more < 0 {
		return nil, errors.New("the wire has less than the client")
	}

	return wire, nil
}

// carryOver carries over the network c is about.
func (c check) carryOver() (traffic, error) {
	if !c.lossy {
		return c.carry()
	}

	if err := setNetwork("lossy"); err != nil {
		return traffic{}, err
	}

	client, err := c.carry()

	return client, errors.Join(err, setNetwork("clean"))
}

// withHeaders adds the headers of the packets of all to t.
func (t traffic) withHeaders(headers int64, all traffic) traffic {
	t.BytesIn += headers * all.PacketsIn
	t.BytesOut += headers * all.PacketsOut

	return t
}

// compare returns how many bytes more than want the dataplane counted since
// before, as soon as they match, else after _flush. What it would count too
// much later is in the next check.
func (c check) compare(log eventLog, before traffic, want expected) (
	in, out int64, err error) {
	for end := time.Now().Add(_flush); ; time.Sleep(_poll) {
		after, err := log.sum(c.protocol)
		if err != nil {
			return 0, 0, err
		}

		got := after.plus(before, -1)

		wanted, err := want()
		if err != nil {
			return 0, 0, err
		}

		in = got.BytesIn - wanted.BytesIn
		out = got.BytesOut - wanted.BytesOut

		if c.matches(in, out) || time.Now().After(end) {
			return in, out, nil
		}
	}
}

func (c check) matches(in, out int64) bool {
	return max(in, -in, out, -out) <= c.slack
}

// setNetwork makes the network of the client lossy, or clean.
func setNetwork(state string) error {
	return script("network.sh", state)
}

// restartDataplane returns once the new one runs and the edge, which calls
// again after 1, 2 then 4 seconds, told it the open connections.
func restartDataplane() error {
	if err := script("dataplane.sh", "restart"); err != nil {
		return err
	}

	time.Sleep(9 * time.Second)

	return nil
}

func script(name, arg string) error {
	out, err := exec.Command("/bin/sh", "/app/"+name, arg).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, arg, err, out)
	}

	return nil
}
