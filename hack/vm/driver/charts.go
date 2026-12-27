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
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	_apiserver = "http://127.0.0.1:8080"
	// _resource the id of the resource in proxy.yaml.
	_resource = "rsrc_shop"
	// _charted how long an event may take to be in the charts.
	_charted = 40 * time.Second
)

// _protocols the BandwidthEvent.protocol values.
var _protocols = []string{"quic", "tcp"}

// chartValues the bandwidth in the charts, by protocol.
type chartValues map[string]*traffic

// console calls the apiserver as the console does.
type console struct{ token string }

// checkCharts compares the charts of the console with all the events of log:
// they went through Kafka, the collector and Timescale.
func checkCharts(log eventLog) error {
	c, err := login()
	if err != nil {
		return err
	}

	for end := time.Now().Add(_charted); ; time.Sleep(time.Second) {
		want, err := log.byProtocol()
		if err != nil {
			return err
		}

		got, err := c.bandwidth()
		if err != nil {
			return err
		}

		same := equal(got, want)
		if !same && time.Now().Before(end) {
			continue
		}

		for _, protocol := range _protocols {
			fmt.Printf("%-34s dataplane %+v\n%-34s charts    %+v\n",
				"charts, "+protocol, *want.of(protocol), "",
				*got.of(protocol))
		}

		if !same {
			return errors.New("the charts are not what was counted")
		}

		return nil
	}
}

// equal tells if a and b are the same, and have both protocols.
func equal(a, b chartValues) bool {
	return !slices.ContainsFunc(_protocols,
		func(protocol string) bool {
			return *a.of(protocol) != *b.of(protocol) ||
				a.of(protocol).BytesOut == 0
		})
}

// of returns the traffic of protocol, to add to.
func (v chartValues) of(protocol string) *traffic {
	if v[protocol] == nil {
		v[protocol] = &traffic{}
	}

	return v[protocol]
}

func (l eventLog) byProtocol() (chartValues, error) {
	values := chartValues{}
	for _, protocol := range _protocols {
		sum, err := l.sum(protocol)
		if err != nil {
			return nil, err
		}

		*values.of(protocol) = sum
	}

	return values, nil
}

// login signs in as the admin of charts.env.
func login() (*console, error) {
	req := &iampb.LoginRequest{EmailOrUsername: "admin",
		Password: "adminadmin"}

	var resp iampb.LoginResponse

	err := new(console).call(http.MethodPut, "/iam/login", req, &resp)
	if err != nil {
		return nil, err
	}

	return &console{token: resp.GetAccessToken()}, nil
}

// bandwidth adds up the points of the chart of each measure.
func (c *console) bandwidth() (chartValues, error) {
	values := chartValues{}
	fields := map[string]func(*traffic) *int64{
		"bytes_in":    func(t *traffic) *int64 { return &t.BytesIn },
		"bytes_out":   func(t *traffic) *int64 { return &t.BytesOut },
		"packets_in":  func(t *traffic) *int64 { return &t.PacketsIn },
		"packets_out": func(t *traffic) *int64 { return &t.PacketsOut },
	}

	for field, of := range fields {
		var resp analyticpb.QueryChartResponse

		err := c.call(http.MethodPost, "/analytic/chart/query",
			chartOf(field), &resp)
		if err != nil {
			return nil, err
		}

		for _, series := range resp.GetSeries() {
			for _, point := range series.GetPoints() {
				*of(values.of(series.GetKey())) += int64(point.GetValue())
			}
		}
	}

	return values, nil
}

// chartOf field over the last minutes, which hold the whole run.
func chartOf(field string) *analyticpb.QueryChartRequest {
	return &analyticpb.QueryChartRequest{
		Query: &analyticpb.ChartQuery{
			Kind:    analyticpb.EventKind_EVENT_KIND_BANDWIDTH,
			Metric:  analyticpb.ChartMetric_CHART_METRIC_SUM,
			Field:   field,
			GroupBy: "protocol",
		},
		ResourceIds: []string{_resource},
		Resolution: typepb.
			HistogramResolution_HISTOGRAM_RESOLUTION_15_MINUTES,
		TimeSeries: true,
	}
}

func (c *console) call(method, path string, in, out proto.Message) error {
	body, err := protojson.Marshal(in)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(method, _apiserver+path,
		bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	client := http.Client{Timeout: 15 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s: %s", path, resp.Status, data)
	}

	return protojson.UnmarshalOptions{DiscardUnknown: true}.
		Unmarshal(data, out)
}
