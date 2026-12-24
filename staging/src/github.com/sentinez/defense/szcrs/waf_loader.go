// Copyright 2025 Duc-Hung Ho.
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

package szcrs

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	crslang "github.com/coreruleset/crslang/types"
	"github.com/sentinez/defense/szmodsec/catalog"
	"github.com/sentinez/defense/szmodsec/gen"
	rulev4160 "github.com/sentinez/defense/szmodsec/gen/v4-16-0"
	rulev4170 "github.com/sentinez/defense/szmodsec/gen/v4-17-0"
	"github.com/sentinez/defense/szruleset"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// ErrUnsupportedVersion no rulesets are generated for the CRS version.
var ErrUnsupportedVersion = errors.New("unsupported core ruleset version")

// ruleGroup a CRS rule file, loaded when its flag is enabled.
type ruleGroup struct {
	flag  Flag // 0 = always loaded
	order []func() *secpb.RulesetRule
}

// versionGroups rule files of a CRS version, in load order.
type versionGroups struct {
	request  []ruleGroup
	response []ruleGroup
}

var _versionGroups = map[secpb.CRSVersion]versionGroups{
	secpb.CRSVersion_CRS_VERSION_V4_16_0: {
		request: []ruleGroup{
			{ReqCommonExceptions, rulev4160.Request905CommonExceptionsOrder},
			{ReqMethodEnforcement, rulev4160.Request911MethodEnforcementOrder},
			{ReqScannerDetection, rulev4160.Request913ScannerDetectionOrder},
			{
				ReqProtocolEnforcement,
				rulev4160.Request920ProtocolEnforcementOrder,
			},
			{ReqProtocolAttack, rulev4160.Request921ProtocolAttackOrder},
			{ReqMultipartAttack, rulev4160.Request922MultipartAttackOrder},
			{ReqAppAttackLFI, rulev4160.Request930ApplicationAttackLfiOrder},
			{ReqAppAttackRFI, rulev4160.Request931ApplicationAttackRfiOrder},
			{ReqAppAttackRCE, rulev4160.Request932ApplicationAttackRceOrder},
			{ReqAppAttackPHP, rulev4160.Request933ApplicationAttackPhpOrder},
			{
				ReqAppAttackGeneric,
				rulev4160.Request934ApplicationAttackGenericOrder,
			},
			{ReqAppAttackXSS, rulev4160.Request941ApplicationAttackXssOrder},
			{ReqAppAttackSQLI, rulev4160.Request942ApplicationAttackSqliOrder},
			{
				ReqAppAttackSessionFixation,
				rulev4160.Request943ApplicationAttackSessionFixationOrder,
			},
			{ReqAppAttackJava, rulev4160.Request944ApplicationAttackJavaOrder},
		},
		// CRS 4.16.0 has no RESPONSE-956-DATA-LEAKAGES-RUBY
		response: []ruleGroup{
			{RespDataLeakages, rulev4160.Response950DataLeakagesOrder},
			{RespDataLeakagesSQL, rulev4160.Response951DataLeakagesSqlOrder},
			{RespDataLeakagesJava, rulev4160.Response952DataLeakagesJavaOrder},
			{RespDataLeakagesPHP, rulev4160.Response953DataLeakagesPhpOrder},
			{RespDataLeakagesIIS, rulev4160.Response954DataLeakagesIisOrder},
			{RespWebShells, rulev4160.Response955WebShellsOrder},
			{0, rulev4160.Response959BlockingEvaluationOrder},
			{0, rulev4160.Response980CorrelationOrder},
		},
	},
	secpb.CRSVersion_CRS_VERSION_V4_17_0: {
		request: []ruleGroup{
			{ReqCommonExceptions, rulev4170.Request905CommonExceptionsOrder},
			{ReqMethodEnforcement, rulev4170.Request911MethodEnforcementOrder},
			{ReqScannerDetection, rulev4170.Request913ScannerDetectionOrder},
			{
				ReqProtocolEnforcement,
				rulev4170.Request920ProtocolEnforcementOrder,
			},
			{ReqProtocolAttack, rulev4170.Request921ProtocolAttackOrder},
			{ReqMultipartAttack, rulev4170.Request922MultipartAttackOrder},
			{ReqAppAttackLFI, rulev4170.Request930ApplicationAttackLfiOrder},
			{ReqAppAttackRFI, rulev4170.Request931ApplicationAttackRfiOrder},
			{ReqAppAttackRCE, rulev4170.Request932ApplicationAttackRceOrder},
			{ReqAppAttackPHP, rulev4170.Request933ApplicationAttackPhpOrder},
			{
				ReqAppAttackGeneric,
				rulev4170.Request934ApplicationAttackGenericOrder,
			},
			{ReqAppAttackXSS, rulev4170.Request941ApplicationAttackXssOrder},
			{ReqAppAttackSQLI, rulev4170.Request942ApplicationAttackSqliOrder},
			{
				ReqAppAttackSessionFixation,
				rulev4170.Request943ApplicationAttackSessionFixationOrder,
			},
			{ReqAppAttackJava, rulev4170.Request944ApplicationAttackJavaOrder},
		},
		response: []ruleGroup{
			{RespDataLeakages, rulev4170.Response950DataLeakagesOrder},
			{RespDataLeakagesSQL, rulev4170.Response951DataLeakagesSqlOrder},
			{RespDataLeakagesJava, rulev4170.Response952DataLeakagesJavaOrder},
			{RespDataLeakagesPHP, rulev4170.Response953DataLeakagesPhpOrder},
			{RespDataLeakagesIIS, rulev4170.Response954DataLeakagesIisOrder},
			{RespWebShells, rulev4170.Response955WebShellsOrder},
			{RespDataLeakagesRuby, rulev4170.Response956DataLeakagesRubyOrder},
			{0, rulev4170.Response959BlockingEvaluationOrder},
			{0, rulev4170.Response980CorrelationOrder},
		},
	},
}

// GenerateRulesets maps the CRS setting to the rule content (SecLang
// directives) loaded into coraza, from the rule files of its version, the
// latest one when unspecified.
// The engine off maps to a rule engine without any ruleset.
func GenerateRulesets(crs *secpb.Crs) (string, error) {
	if !Enabled(crs) {
		return "SecRuleEngine Off\n", nil
	}

	version := catalog.Resolve(crs.GetVersion())

	groups, ok := _versionGroups[version]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedVersion, version)
	}

	if err := validateSetting(crs); err != nil {
		return "", err
	}

	scoped, err := scopedDirectives(crs)
	if err != nil {
		return "", err
	}

	rulesets := newLoader(crs)
	loadRulesets(rulesets, groups, crs, scoped)

	directives := rulesets.Export()
	if err := checkLines(directives); err != nil {
		return "", err
	}

	return directives, nil
}

// _maxLine the bytes of a line the SecLang parser of Coraza v3.8.1 does
// not read: it stops there without an error, and no rule after the line is
// loaded.
const _maxLine = bufio.MaxScanTokenSize

// checkLines refuses directives with a line of _maxLine bytes or more: a
// setting that cannot be loaded whole must not run as an empty one.
func checkLines(directives string) error {
	for line := range strings.Lines(directives) {
		if len(line) >= _maxLine {
			return fmt.Errorf(
				"%w: a directive of %d bytes, the limit is %d: %.80q",
				ErrInvalidSetting, len(line), _maxLine, line,
			)
		}
	}

	return nil
}

// loadRulesets the load order matters: the setting overrides the setup
// rules before the CRS reads them, global exclusions and overrides change
// rules that must already be defined. scoped are the scoped rules of crs
// (scopedDirectives).
func loadRulesets(
	rulesets *szruleset.Loader,
	groups versionGroups,
	crs *secpb.Crs,
	scoped []crslang.ChainableDirective,
) {
	flag := FlagOf(crs.GetCategories())

	// load setup rules, then the setting on top of them
	rulesets.Load(gen.SetupOrder)
	rulesets.Write(setupDirectives(crs, scoped))

	// load init rule
	rulesets.Load(gen.Request901InitializationOrder)

	// load core rulesets
	loadGroups(rulesets, groups.request, flag)

	// load extension rules
	rulesets.Load(gen.AuditOrder)
	rulesets.Load(gen.DefaultOrder)

	// load evaluation rules
	rulesets.Load(gen.Request949BlockingEvaluationOrder)

	loadGroups(rulesets, groups.response, flag)

	// load global exclusions and overrides
	rulesets.Write(globalDirectives(crs, rulesets.Loaded))
}

func loadGroups(rulesets *szruleset.Loader, groups []ruleGroup, flag Flag) {
	for _, g := range groups {
		if g.flag == 0 || flag&(AllCRS|g.flag) != 0 {
			rulesets.Load(g.order)
		}
	}
}
