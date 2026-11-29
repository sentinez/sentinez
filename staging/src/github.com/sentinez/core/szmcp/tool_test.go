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

package szmcp

import (
	"context"
	"errors"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errEmpty = errors.New("empty name")

type echoIn struct {
	Name string `json:"name" jsonschema:"the name to echo"`
}

type echoOut struct {
	Echo string `json:"echo"`
}

// echo a Handler that echoes its name, failing on an empty one.
type echo struct{}

func (echo) Spec() Spec {
	return Spec{
		Name:        "echo",
		Title:       "Echo",
		Description: "Echo a name",
		Effect:      EffectReadOnly,
	}
}

func (echo) Handle(_ context.Context, in echoIn) (echoOut, error) {
	if in.Name == "" {
		return echoOut{}, errEmpty
	}

	return echoOut{Echo: in.Name}, nil
}

// newClient an initialized in-process client of a Server serving echo.
func newClient(t *testing.T) *client.Client {
	t.Helper()

	s := New("test", "1.0.0", NewTool(echo{}))
	c, err := client.NewInProcessClient(s.mcp)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	require.NoError(t, c.Start(t.Context()))
	_, err = c.Initialize(t.Context(), mcp.InitializeRequest{
		Params: mcp.InitializeParams{
			ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
		},
	})
	require.NoError(t, err)

	return c
}

func call(t *testing.T, args map[string]any) *mcp.CallToolResult {
	t.Helper()

	res, err := newClient(t).CallTool(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "echo", Arguments: args},
	})
	require.NoError(t, err)
	require.NotNil(t, res)

	return res
}

func TestToolSpec(t *testing.T) {
	res, err := newClient(t).ListTools(t.Context(), mcp.ListToolsRequest{})

	require.NoError(t, err)
	require.Len(t, res.Tools, 1)
	tool := res.Tools[0]
	assert.Equal(t, "echo", tool.Name)
	assert.Equal(t, "Echo", tool.Title)
	assert.Equal(t, "Echo a name", tool.Description)
	assert.Equal(t, mcp.ToBoolPtr(true), tool.Annotations.ReadOnlyHint)
	assert.Equal(t, mcp.ToBoolPtr(false), tool.Annotations.DestructiveHint)
	assert.Equal(t, []string{"name"}, tool.InputSchema.Required)
}

func TestToolCall(t *testing.T) {
	res := call(t, map[string]any{"name": "Sentinez"})

	assert.False(t, res.IsError)
	assert.Equal(t, map[string]any{"echo": "Sentinez"},
		res.StructuredContent)
}

func TestToolCallFails(t *testing.T) {
	res := call(t, map[string]any{"name": ""})

	assert.True(t, res.IsError)
}

func TestEffectHints(t *testing.T) {
	tests := []struct {
		name            string
		give            Effect
		wantReadOnly    bool
		wantDestructive bool
	}{
		{name: "zero is destructive", give: Effect(0), wantDestructive: true},
		{name: "additive", give: EffectAdditive},
		{name: "read only", give: EffectReadOnly, wantReadOnly: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := mcp.NewTool("t", tt.give.options()...)

			assert.Equal(t, mcp.ToBoolPtr(tt.wantReadOnly),
				tool.Annotations.ReadOnlyHint)
			assert.Equal(t, mcp.ToBoolPtr(tt.wantDestructive),
				tool.Annotations.DestructiveHint)
		})
	}
}
