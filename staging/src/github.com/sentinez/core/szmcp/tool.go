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

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Effect what a tool does to the data it reaches, a hint the clients use
// to ask the user before a call.
type Effect int

const (
	// EffectDestructive the tool may delete or overwrite: the default, as
	// in MCP.
	EffectDestructive Effect = iota
	// EffectAdditive the tool writes, but only adds.
	EffectAdditive
	// EffectReadOnly the tool changes nothing.
	EffectReadOnly
)

// Spec what the clients are told of a tool.
type Spec struct {
	// Name the id the clients call the tool by, e.g. "list_secrules".
	Name string
	// Title the name shown to the users; the clients show Name without.
	Title       string
	Description string
	Effect      Effect
}

// Handler the business logic of a tool. In is the struct of its
// arguments, decoded from the JSON of the call; the clients get its schema
// from the json and jsonschema tags of its fields (a field without
// omitempty is required, `jsonschema:"..."` describes it). Out is the
// struct of its result, sent as structured content. An error of Handle is
// reported to the model as a failed call, not as a protocol error.
type Handler[In, Out any] interface {
	Spec() Spec
	Handle(ctx context.Context, in In) (Out, error)
}

// Tool a Handler ready to be served by New.
type Tool struct {
	tool    mcp.Tool
	handler server.ToolHandlerFunc
}

// NewTool adapts h to mcp-go.
func NewTool[In, Out any](h Handler[In, Out]) Tool {
	spec := h.Spec()

	return Tool{
		tool: mcp.NewTool(spec.Name, append(spec.Effect.options(),
			mcp.WithToolTitle(spec.Title),
			mcp.WithDescription(spec.Description),
			mcp.WithInputSchema[In](),
			mcp.WithOutputSchema[Out](),
		)...),
		handler: mcp.NewStructuredToolHandler(func(ctx context.Context,
			_ mcp.CallToolRequest, in In) (Out, error) {
			return h.Handle(ctx, in)
		}),
	}
}

// options the annotations of e.
func (e Effect) options() []mcp.ToolOption {
	return []mcp.ToolOption{
		mcp.WithReadOnlyHintAnnotation(e == EffectReadOnly),
		mcp.WithDestructiveHintAnnotation(e == EffectDestructive),
	}
}
