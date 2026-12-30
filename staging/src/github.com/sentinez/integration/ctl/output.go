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

package ctl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	_formatTable = "table"
	_formatYAML  = "yaml"
	_formatJSON  = "json"
)

func addOutput(cmd *cobra.Command, format *string) {
	cmd.Flags().StringVarP(format, "output", "o", "",
		"table, yaml or json (default a table for a list, yaml for one)")
}

// formatOf the format given, or fallback.
func formatOf(given, fallback string) (string, error) {
	switch given {
	case "":
		return fallback, nil
	case _formatTable, _formatYAML, _formatJSON:
		return given, nil
	default:
		return "", fmt.Errorf("unknown output %q: want table, yaml or json",
			given)
	}
}

func printf(cmd *cobra.Command, format string, args ...any) error {
	_, err := fmt.Fprintf(cmd.OutOrStdout(), format, args...)

	return err
}

// note tells the user something beside the output of the command.
func note(cmd *cobra.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "note: "+format+"\n", args...)
}

type table struct {
	rows [][]string
}

func newTable(header ...string) *table {
	return &table{rows: [][]string{header}}
}

func (t *table) add(cells ...string) {
	t.rows = append(t.rows, cells)
}

func (t *table) write(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 3 /* padding */, ' ', 0)
	for _, row := range t.rows {
		for i, cell := range row {
			// a control character would break the row, or the terminal
			row[i] = strings.Map(printable, cell)
		}

		if _, err := fmt.Fprintln(tw, strings.Join(row, "\t")); err != nil {
			return err
		}
	}

	return tw.Flush()
}

func printable(r rune) rune {
	if r < ' ' || r == 0x7f {
		return ' '
	}

	return r
}

func join(values []string) string {
	return strings.Join(values, ",")
}

// enumText the value of an enum without its prefix, in lower case.
func enumText(value fmt.Stringer, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(value.String(), prefix))
}

// writeSettings writes settings as proxy configs.
func writeSettings(w io.Writer, format string,
	settings []*edgepb.Setting) error {
	messages := make([]proto.Message, 0, len(settings))
	for _, s := range settings {
		messages = append(messages, s)
	}

	return writeAll(w, format, messages, func(m proto.Message) ([]byte,
		error) {
		s, _ := m.(*edgepb.Setting)

		return proxyconfig.Marshal(s)
	})
}

// writeMessages writes messages, parts of a setting.
func writeMessages(w io.Writer, format string,
	messages []proto.Message) error {
	return writeAll(w, format, messages, proxyconfig.MarshalMessage)
}

// writeAll writes messages as the documents toYAML makes, separated by
// "---", or as a JSON array.
func writeAll(w io.Writer, format string, messages []proto.Message,
	toYAML func(proto.Message) ([]byte, error)) error {
	if format == _formatJSON {
		return writeJSON(w, messages)
	}

	docs := make([][]byte, 0, len(messages))
	for _, m := range messages {
		doc, err := toYAML(m)
		if err != nil {
			return err
		}

		docs = append(docs, doc)
	}

	_, err := w.Write(bytes.Join(docs, []byte("---\n")))

	return err
}

func writeJSON(w io.Writer, messages []proto.Message) error {
	raw := make([]json.RawMessage, 0, len(messages))
	for _, m := range messages {
		data, err := protojson.Marshal(m)
		if err != nil {
			return err
		}

		raw = append(raw, data)
	}

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	return enc.Encode(raw)
}
