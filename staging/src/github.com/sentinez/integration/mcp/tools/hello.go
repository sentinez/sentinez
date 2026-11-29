// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package tools the MCP tools of Sentinez: each is the business logic of a
// szmcp.Handler, mcp-go left to szmcp.
package tools

import (
	"context"
	"errors"

	"github.com/sentinez/core/szmcp"
)

var errNoName = errors.New("hello: no name")

var _ szmcp.Handler[HelloIn, HelloOut] = Hello{}

// HelloIn the arguments of Hello.
type HelloIn struct {
	Name string `json:"name" jsonschema:"name of the person to greet"`
}

// HelloOut the result of Hello.
type HelloOut struct {
	Message string `json:"message"`
}

// Hello greets a name: the hello world tool.
type Hello struct{}

// Spec implements szmcp.Handler.
func (Hello) Spec() szmcp.Spec {
	return szmcp.Spec{
		Name:        "hello",
		Title:       "Hello",
		Description: "Say hello to someone",
		Effect:      szmcp.EffectReadOnly,
	}
}

// Handle implements szmcp.Handler.
func (Hello) Handle(_ context.Context, in HelloIn) (HelloOut, error) {
	if in.Name == "" {
		return HelloOut{}, errNoName
	}

	return HelloOut{Message: "Hello, " + in.Name + "!"}, nil
}
