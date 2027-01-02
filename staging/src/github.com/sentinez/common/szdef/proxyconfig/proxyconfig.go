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

// Package proxyconfig reads and writes the proxy configs (proxy.yaml): the
// setting of a resource on the edge, as YAML whose fields are named as in
// the JSON of its protobuf message.
package proxyconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"regexp"
	"strings"

	"github.com/goccy/go-yaml"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var errMissingSetting = errors.New("missing 'setting' in configuration")

// Parse decodes the 'setting' block of a proxy config.
func Parse(data []byte) (*edgepb.Setting, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse proxy config: %w", err)
	}

	settingRaw, ok := raw["setting"]
	if !ok {
		return nil, errMissingSetting
	}

	setting := &edgepb.Setting{}
	if err := decode(settingRaw, setting); err != nil {
		return nil, fmt.Errorf("decode setting: %w", err)
	}

	return setting, nil
}

// _separator the line between two documents. No line of a value starts
// with it: the ones of a block are indented.
var _separator = regexp.MustCompile(`(?m)^---[ \t\r]*$`)

// Documents the documents of data, separated by "---", with their number
// from 1; those that hold nothing but comments are skipped.
func Documents(data []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		for i, doc := range _separator.Split(string(data), -1) {
			if !isBlank(doc) && !yield(i+1, []byte(doc)) {
				return
			}
		}
	}
}

func isBlank(doc string) bool {
	for line := range strings.Lines(doc) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return false
		}
	}

	return true
}

// ParseAll decodes the 'setting' block of each of the Documents of data.
func ParseAll(data []byte) ([]*edgepb.Setting, error) {
	var settings []*edgepb.Setting
	for n, doc := range Documents(data) {
		setting, err := Parse(doc)
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", n, err)
		}

		settings = append(settings, setting)
	}

	return settings, nil
}

// Marshal encodes setting as a proxy config, which Parse decodes back.
func Marshal(setting *edgepb.Setting) ([]byte, error) {
	value, err := ordered(setting)
	if err != nil {
		return nil, err
	}

	return encode(yaml.MapSlice{{Key: "setting", Value: value}})
}

// MarshalMessage encodes m, a part of a setting or a message holding one,
// which UnmarshalMessage decodes back.
func MarshalMessage(m proto.Message) ([]byte, error) {
	value, err := ordered(m)
	if err != nil {
		return nil, err
	}

	return encode(value)
}

// UnmarshalMessage decodes data into m; a field m does not have fails.
func UnmarshalMessage(data []byte, m proto.Message) error {
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	return decode(raw, m)
}

// decode sets m from raw, a decoded YAML value.
func decode(raw any, m proto.Message) error {
	data, err := json.Marshal(raw)
	if err != nil {
		return err
	}

	return protojson.Unmarshal(data, m)
}

// ordered the value of m for the YAML encoder, in the order of its fields.
func ordered(m proto.Message) (any, error) {
	data, err := protojson.Marshal(m)
	if err != nil {
		return nil, err
	}

	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()

	return orderedValue(dec)
}

// orderedValue the next JSON value of dec, its objects as yaml.MapSlice.
func orderedValue(dec *json.Decoder) (any, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}

	switch t := token.(type) {
	case json.Delim:
		if t == '{' {
			return orderedObject(dec)
		}

		return orderedArray(dec)
	case string:
		return textOf(t), nil
	case json.Number:
		// as is, where the encoder quotes a json.Number
		return number(t), nil
	default:
		return t, nil
	}
}

func orderedObject(dec *json.Decoder) (any, error) {
	object := yaml.MapSlice{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}

		value, err := orderedValue(dec)
		if err != nil {
			return nil, err
		}

		object = append(object, yaml.MapItem{Key: key, Value: value})
	}

	_, err := dec.Token()

	return object, err
}

func orderedArray(dec *json.Decoder) (any, error) {
	array := []any{}
	for dec.More() {
		value, err := orderedValue(dec)
		if err != nil {
			return nil, err
		}

		array = append(array, value)
	}

	_, err := dec.Token()

	return array, err
}

// quoted a string encoded between double quotes, as JSON escapes it.
type quoted string

// MarshalYAML implements yaml.BytesMarshaler.
func (q quoted) MarshalYAML() ([]byte, error) {
	return json.Marshal(string(q))
}

// number a JSON number, encoded as it is written.
type number json.Number

// MarshalYAML implements yaml.BytesMarshaler.
func (n number) MarshalYAML() ([]byte, error) {
	return []byte(n), nil
}

// textOf s as the encoder keeps it: a text of several lines is a literal
// block, readable, unless the block would not give it back.
func textOf(s string) any {
	first, _, multiline := strings.Cut(s, "\n")
	if strings.Contains(s, "\r") ||
		(!multiline && strings.Contains(s, "\t")) {
		return quoted(s)
	}

	// the encoder leaves it bare, and it reads as the key of a mapping
	if strings.HasPrefix(s, "? ") {
		return quoted(s)
	}

	if multiline && (strings.TrimSpace(first) == "" ||
		strings.HasPrefix(first, " ") || strings.HasPrefix(first, "\t") ||
		strings.TrimSpace(lastLine(s)) == "" || strings.HasSuffix(s, " ")) {
		return quoted(s)
	}

	return s
}

// lastLine the last line of s, without the line break that ends it.
func lastLine(s string) string {
	s = strings.TrimSuffix(s, "\n")

	return s[strings.LastIndexByte(s, '\n')+1:]
}

func encode(value any) ([]byte, error) {
	return yaml.MarshalWithOptions(value, yaml.Indent(2),
		yaml.IndentSequence(true), yaml.UseLiteralStyleIfMultiline(true))
}
