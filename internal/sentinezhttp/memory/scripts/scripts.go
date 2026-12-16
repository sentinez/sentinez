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

// Package scripts holds the compiled Lua scripts of each namespace.
package scripts

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/sentinez/core/modules/szrule/rulescript"
	"github.com/sentinez/core/modules/szscript"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szsync"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrExprAndScript a rule has an expr and a script.
	ErrExprAndScript = errors.New("expr and script are exclusive")
)

// Scripts the compiled scripts by namespace.
type Scripts struct {
	sets *szsync.Map[string, []*szscript.Program]
}

func New() *Scripts {
	return &Scripts{sets: szsync.NewMap[string, []*szscript.Program]()}
}

// Store replaces the scripts of namespace with Build of scripts. A script
// that does not compile fails the whole call and leaves the previous
// scripts in place.
func (s *Scripts) Store(namespace string, scripts []*edgepb.Script) error {
	programs, err := s.Build(namespace, scripts)
	if err != nil {
		return err
	}

	s.Swap(namespace, programs)

	return nil
}

// Build compiles the enabled scripts of namespace, in their given order,
// storing nothing. A script whose name and source did not change is kept
// as compiled, with its warm Lua states. A script that does not compile
// fails it.
func (s *Scripts) Build(namespace string, scripts []*edgepb.Script,
) ([]*szscript.Program, error) {
	held := s.Load(namespace)
	programs := make([]*szscript.Program, 0, len(scripts))

	for _, sc := range scripts {
		if sc.GetDisabled() {
			continue
		}

		p, err := compiled(held, cmp.Or(sc.GetName(), sc.GetId()),
			sc.GetSource())
		if err != nil {
			return nil, fmt.Errorf("scripts: %w", err)
		}

		programs = append(programs, p)
	}

	return programs, nil
}

// Swap replaces the scripts of namespace with programs, built by Build;
// none removes them.
func (s *Scripts) Swap(namespace string, programs []*szscript.Program) {
	if len(programs) == 0 {
		s.sets.Delete(namespace)
		return
	}

	s.sets.Store(namespace, programs)
}

// compiled the program of held with name and source, or a new one.
func compiled(held []*szscript.Program, name,
	source string) (*szscript.Program, error) {

	for _, p := range held {
		if p.Name() == name && p.Source() == source {
			return p, nil
		}
	}

	return szscript.Compile(name, source)
}

// Load returns the scripts of namespace. The result is shared and must not
// be modified.
func (s *Scripts) Load(namespace string) []*szscript.Program {
	programs, _ := s.sets.Load(namespace)

	return programs
}

// LoadContext returns the scripts of the namespace of the request.
func (s *Scripts) LoadContext(ctx szhttp.Context) []*szscript.Program {
	if s == nil || ctx == nil {
		return nil
	}

	return s.Load(econtext.Extra(ctx).GetNamespace())
}

// Delete removes what namespace holds.
func (s *Scripts) Delete(namespace string) {
	s.sets.Delete(namespace)
}

// Rule r with its secrule script converted by rulescript.FromScript to the
// expr and action it declares: the runtime evaluates every rule by szrule
// and runs no Lua. r itself when it has no script. A rule with an expr too
// fails with ErrExprAndScript, a script outside of the declarative form
// with an error wrapping szscript.ErrNotDeclarative.
func Rule(r *secrulepb.SecRule) (*secrulepb.SecRule, error) {
	if err := checkScript(r); err != nil {
		return nil, err
	}

	if r.GetScript() == "" {
		return r, nil
	}

	expr, action, err := rulescript.FromScript(r.GetScript())
	if err != nil {
		return nil, err
	}

	return converted(r, expr, action), nil
}

// KeyRule r with its rate limiter script converted like Rule, by
// rulescript.FromKeyScript: the requests its expr matches are counted
// under the client IP.
func KeyRule(r *secrulepb.SecRule) (*secrulepb.SecRule, error) {
	if err := checkScript(r); err != nil {
		return nil, err
	}

	if r.GetScript() == "" {
		return r, nil
	}

	expr, err := rulescript.FromKeyScript(r.GetScript())
	if err != nil {
		return nil, err
	}

	return converted(r, expr, r.GetAction()), nil
}

func checkScript(r *secrulepb.SecRule) error {
	if r.GetScript() != "" && len(r.GetExpr().GetOrCondition()) > 0 {
		return ErrExprAndScript
	}

	return nil
}

// converted a copy of r with expr and action in place of its script.
func converted(r *secrulepb.SecRule, expr *rulepb.Expression,
	action *rulepb.SecurityAction) *secrulepb.SecRule {

	c := proto.CloneOf(r)
	c.Script, c.Expr, c.Action = "", expr, action

	return c
}
