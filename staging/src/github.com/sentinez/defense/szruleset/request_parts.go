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

package szruleset

import (
	"bytes"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
	"github.com/corazawaf/coraza/v3/types"
)

const (
	// _maxParts the most parts of a multipart body the WAF reads: it
	// creates a temporary file for each one with a file name, two when it
	// is quoted-printable.
	_maxParts = 1000
	// _partsVar the TX variable of the parts of a body beyond _maxParts.
	_partsVar = "sz_parts"
)

// refuseParts runs phase 2 without body, which has more than _maxParts
// parts: a rule on TX:sz_parts names the refusal in the event (szcrs), and
// without one the request is refused all the same. It reports false, and
// does nothing, for another body.
func refuseParts(tx types.Transaction, body []byte) (bool, error) {
	state, ok := tx.(plugintypes.TransactionState)
	if !ok || tx.IsRuleEngineOff() {
		return false, nil
	}

	n := countParts(state.Variables(), body)
	if n <= _maxParts {
		return false, nil
	}

	state.Variables().TX().Set(_partsVar, []string{strconv.Itoa(n)})

	if _, err := tx.ProcessRequestBody(); err != nil {
		return true, err
	}

	// of DetectionOnly, only noted: the first one is kept
	if !tx.IsInterrupted() {
		state.Interrupt(&types.Interruption{
			Status: http.StatusBadRequest, Action: "deny",
		})
	}

	return true, nil
}

// countParts the most parts the WAF may read in body, 0 when it does not
// read it as a multipart one: the delimiters of the boundary, as the WAF
// finds it, wherever they are, the closing one included up to _maxParts. The
// processor and the type are the ones of the transaction, not of the
// request, which may have several.
func countParts(vars plugintypes.TransactionVariables, body []byte) int {
	if !strings.EqualFold(vars.RequestBodyProcessor().Get(), "multipart") {
		return 0
	}

	contentType := vars.RequestHeaders().Get("content-type")
	if len(contentType) == 0 {
		return 0
	}

	_, params, err := mime.ParseMediaType(contentType[0])
	if err != nil || params["boundary"] == "" {
		return 0
	}

	delimiter := []byte("--" + params["boundary"])
	n := bytes.Count(body, delimiter)

	// looked for only when it decides: it is at the end of the body
	if n > _maxParts && bytes.Contains(body, append(delimiter, "--"...)) {
		n-- // the closing one
	}

	return n
}
