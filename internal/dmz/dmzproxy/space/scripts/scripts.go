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

// Package scripts compiles the Lua scripts of a namespace, and converts the
// ones of its rules.
package scripts

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/sentinez/defense/szrule"
	"github.com/sentinez/defense/szrule/rulescript"
	"github.com/sentinez/defense/szscript"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"google.golang.org/protobuf/proto"
)

var (
	// ErrExprAndScript a rule has an expr and a script.
	ErrExprAndScript = errors.New("expr and script are exclusive")
)

// Build compiles the enabled scripts of scripts, in their given order. A
// script of prev, the ones the namespace runs, whose name and source did not
// change is kept as compiled, with its warm Lua states. A script that does
// not compile fails it.
func Build(prev []*szscript.Program, scripts []*edgepb.Script,
) ([]*szscript.Program, error) {
	programs := make([]*szscript.Program, 0, len(scripts))

	for _, sc := range scripts {
		if sc.GetDisabled() {
			continue
		}

		p, err := compiled(prev, cmp.Or(sc.GetName(), sc.GetId()),
			sc.GetSource())
		if err != nil {
			return nil, fmt.Errorf("scripts: %w", err)
		}

		programs = append(programs, p)
	}

	return programs, nil
}

// compiled the program of prev with name and source, or a new one.
func compiled(prev []*szscript.Program, name,
	source string) (*szscript.Program, error) {

	for _, p := range prev {
		if p.Name() == name && p.Source() == source {
			return p, nil
		}
	}

	return szscript.Compile(name, source)
}

// Rule r with its secrule script converted by rulescript.FromScript to the
// expr and action it declares: the runtime evaluates every rule by szrule
// and runs no Lua. r itself when it has no script. A rule with an expr too
// fails with ErrExprAndScript, a script outside of the declarative form
// with an error wrapping szscript.ErrNotDeclarative, a condition the schema
// refuses, which would never match, with szrule.ErrInvalidCondition.
func Rule(r *secpb.SecRule) (*secpb.SecRule, error) {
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

	return converted(r, expr, action)
}

// KeyRule r with its rate limiter script converted like Rule, by
// rulescript.FromKeyScript: the requests its expr matches are counted
// under the client IP.
func KeyRule(r *secpb.SecRule) (*secpb.SecRule, error) {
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

	return converted(r, expr, r.GetAction())
}

func checkScript(r *secpb.SecRule) error {
	if r.GetScript() != "" && len(r.GetExpr().GetOrCondition()) > 0 {
		return ErrExprAndScript
	}

	return nil
}

// converted a copy of r with expr and action in place of its script, once
// expr is valid.
func converted(r *secpb.SecRule, expr *secpb.Expression,
	action *secpb.SecurityAction) (*secpb.SecRule, error) {

	if err := validate(expr); err != nil {
		return nil, err
	}

	c := proto.CloneOf(r)
	c.Script, c.Expr, c.Action = "", expr, action

	return c, nil
}

// validate checks expr, converted from a script, against the schema of the
// conditions. An empty group, which the schema refuses, is a return without
// condition.
func validate(expr *secpb.Expression) error {
	groups := slices.DeleteFunc(slices.Clone(expr.GetOrCondition()),
		func(g *secpb.AndCondition) bool { return proto.Size(g) == 0 })

	return szrule.ValidateScripted(&secpb.Expression{OrCondition: groups})
}
