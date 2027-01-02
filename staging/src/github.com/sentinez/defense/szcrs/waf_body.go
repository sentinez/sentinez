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
package szcrs

import (
	"bytes"

	"github.com/sentinez/defense/szruleset"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// _queryArgumentsRule refuses a request with more query arguments than
// Coraza collects (SecArgumentsLimit, 1000): it drops the others, which no
// rule then inspects, while the upstream gets them all. It holds with every
// category and without body access. Only the query is read in phase 1: rule
// 200005 refuses the bodies beyond the limit, with the same status. Its ID
// is the one of the rule on this limit in coraza.conf-recommended.
//
//nolint:lll
const _queryArgumentsRule = `SecRule ARGUMENTS_LIMIT_REACHED "@eq 1" "id:200004,phase:1,deny,status:400,t:none,log,msg:'Too many query arguments to inspect',severity:2"
`

// _bodyLimitRules refuse a request with more than 128 KiB of body to
// inspect: the rules take some 9 ms of CPU per KB, and nothing stops them
// before the end. It is the SecRequestBodyNoFilesLimit of the ModSecurity
// recommended setup, which Coraza does not implement: the content of the
// files of a multipart body, no rule reading it, only counts in
// SecRequestBodyLimit.
//
// The part of a multipart body to inspect is the part headers, that is the
// body without the files and the fields (Coraza counts both in
// FILES_COMBINED_SIZE), and the arguments: the fields, the query, and the
// files another parser would read as a field.
//
// Each value of a JSON body is an argument named by its whole path, so a
// long path of many values is a lot more to inspect than the body: 200023
// refuses the documents beyond 256 KiB of arguments, twice the limit: an
// ordinary document stays well under twice its size (Coraza, readJSON).
//
// Coraza creates a file for each file of a multipart body, which 200024
// keeps to 1000 parts: szruleset counts them, and runs phase 2 with
// TX:sz_parts, only set beyond them, in place of the body.
//
// They come first in phase 2. The skipAfter names no marker, so it skips the
// rest of the phase: DetectionOnly, which goes on past a deny, does not pay
// for the inspection either.
//
//nolint:lll
const _bodyLimitRules = `SecRule TX:sz_parts "@gt 0" "id:200024,phase:2,deny,status:400,t:none,log,msg:'Too many parts in the multipart request body',logdata:'%{tx.sz_parts} parts',severity:2,skipAfter:SZ_END_PHASE"
SecAction "id:200020,phase:2,pass,t:none,nolog,setvar:tx.sz_body=%{request_body_length}"
SecRule REQBODY_PROCESSOR "@streq MULTIPART" "id:200021,phase:2,pass,t:none,nolog,setvar:tx.sz_body=-%{files_combined_size},setvar:tx.sz_body=+%{args_combined_size}"
SecRule TX:sz_body "@gt 131072" "id:200022,phase:2,deny,status:413,t:none,log,msg:'Request body too large to inspect',logdata:'%{tx.sz_body} bytes',severity:2,skipAfter:SZ_END_PHASE"
SecRule REQBODY_PROCESSOR "@streq JSON" "id:200023,phase:2,deny,status:413,t:none,log,msg:'JSON request body too large to inspect',logdata:'%{args_combined_size} bytes',severity:2,skipAfter:SZ_END_PHASE,chain"
SecRule ARGS_COMBINED_SIZE "@gt 262144" "t:none"
`

// _requestBodyRules make the WAF read a body in its own format, or refuse
// it: on a body it cannot parse Coraza only raises REQBODY_ERROR and goes
// on, with nothing of the body to inspect, while the upstream may well read
// it. They are the rules coraza.conf-recommended adds to the CRS, with
// their IDs, and in the same place: before the CRS, whose rule 901350 has
// the bodies without a processor read as a form.
//
// Coraza also stops collecting arguments at SecArgumentsLimit (1000): 200005
// refuses the forms and JSON documents beyond it. A body of another type is
// no list of arguments, only read as one: it may hold any number of "&".
//
//nolint:lll
const _requestBodyRules = `SecRule REQUEST_HEADERS:Content-Type "@rx ^[^a-z]*(?:application/(?:soap\+)?|text/)xml" "id:200000,phase:1,pass,t:none,t:lowercase,nolog,ctl:requestBodyProcessor=XML"
SecRule REQUEST_HEADERS:Content-Type "@rx ^[^a-z]*application/(?:json(?:[\s;,]|$)|[^\s;,]*\+json)" "id:200001,phase:1,pass,t:none,t:lowercase,nolog,ctl:requestBodyProcessor=JSON"
SecRule REQBODY_ERROR "!@eq 0" "id:200002,phase:2,deny,status:400,t:none,log,msg:'Failed to parse request body',logdata:'%{reqbody_error_msg}',severity:2"
SecRule MULTIPART_STRICT_ERROR "!@eq 0" "id:200003,phase:2,deny,status:400,t:none,log,msg:'Multipart request body failed strict validation',severity:2"
SecRule ARGUMENTS_LIMIT_REACHED "@eq 1" "id:200005,phase:2,deny,status:400,t:none,log,msg:'Too many arguments to inspect',severity:2,chain"
SecRule REQUEST_HEADERS:Content-Type "@rx ^[^a-z]*(?:application/(?:x-www-form-urlencoded|json(?:[\s;,]|$)|[^\s;,]*\+json)|multipart/form-data)" "t:none,t:lowercase"
`

var (
	_xmlText = []byte("XML:/*")
	_xmlAttr = []byte("XML://@*")
	_xmlBoth = []byte("XML:/*|XML://@*")
)

// _rfiRules the thousands of the IDs of the RFI rules.
const _rfiRules = 931

// xmlAttributes has the rules inspecting the text of an XML body inspect
// its attributes too, which most rules of the CRS leave out: read as a form
// (without rule 200000) the body was inspected whole. The RFI rules keep
// their targets: they would match the URL of any xmlns.
func xmlAttributes(rule *secpb.RulesetRule, conf []byte) []byte {
	if szruleset.RuleId(rule)/1000 == _rfiRules ||
		bytes.Contains(conf, _xmlAttr) {
		return conf
	}

	return bytes.ReplaceAll(conf, _xmlText, _xmlBoth)
}
