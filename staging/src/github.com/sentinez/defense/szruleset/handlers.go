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

package szruleset

import (
	"bytes"
	"fmt"
	"net"
	"strconv"

	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/experimental"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
)

// processRequestHandler runs phases 1 and 2 on the request of ctx: an
// interruption is an InterruptedError.
func processRequestHandler(ctx szhttp.Context, tx types.Transaction) error {
	it, err := processRequest(ctx, tx)
	if err != nil {
		return err
	}

	if it != nil {
		return interrupted(it)
	}

	return nil
}

func debugLogger(tx types.Transaction, err error, msg string) {
	tx.DebugLogger().
		Error().
		Err(err).
		Msg(msg)
}

// processRequest ...
// ref: https://github.com/corazawaf/coraza/blob/main/http/middleware.go#L27
func processRequest(ctx szhttp.Context,
	tx types.Transaction) (*types.Interruption, error) {

	if it := processRequestHeader(ctx, tx); it != nil {
		return it, nil
	}

	if it, err := processRequestBody(ctx, tx); err != nil {
		return nil, err

	} else if it != nil {
		return it, nil
	}

	return nil, nil
}

func processRequestHeader(ctx szhttp.Context,
	tx types.Transaction) *types.Interruption {

	processRequestConnection(ctx, tx)

	host := bytesconv.B2s(ctx.Host())
	if host != "" {
		tx.AddRequestHeader("Host", host)
		// the rules limited to a host (szcrs) read this one
		tx.SetServerName(
			bytesconv.B2s(szhttp.NormalizeHost(ctx.Host())),
		)
	}

	for _, transferEncoding := range ctx.HeaderValues(
		szbytestr.HeaderTransferEncoding) {
		tx.AddRequestHeader(
			httpconst.HeaderTransferEncoding,
			bytesconv.B2s(transferEncoding),
		)
	}

	in := tx.ProcessRequestHeaders()
	if in != nil {
		return in
	}

	return nil
}

func processRequestConnection(ctx szhttp.Context, tx types.Transaction) {
	client, cport := clientAddr(ctx)

	tx.ProcessConnection(client, cport, "", 0)
	tx.ProcessURI(
		bytesconv.B2s(ctx.URI()),
		bytesconv.B2s(ctx.Method()),
		ctx.Protocol(),
	)
	ctx.VisitRequestHeaders(func(k, v []byte) {
		// added once by processRequestHeader
		if bytes.EqualFold(k, szbytestr.HeaderHost) ||
			bytes.EqualFold(k, szbytestr.HeaderTransferEncoding) {
			return
		}

		tx.AddRequestHeader(bytesconv.B2s(k), bytesconv.B2s(v))
	})
}

func processRequestBody(ctx szhttp.Context,
	tx types.Transaction) (*types.Interruption, error) {

	if !tx.IsRequestBodyAccessible() {
		return tx.ProcessRequestBody()
	}

	it, err := writeRequestBody(ctx, tx)
	if err != nil || it != nil {
		return it, err
	}

	return tx.ProcessRequestBody()
}

// writeRequestBody gives the WAF the body ctx.Body read, the first
// BodyLimit bytes of it: the request body stays whole for the upstream. The
// limit of ctx is the SecRequestBodyLimit of the WAF, so a longer body
// still reaches it, and SecRequestBodyLimitAction applies (Reject: 413).
func writeRequestBody(ctx szhttp.Context,
	tx types.Transaction) (*types.Interruption, error) {

	body := ctx.Body()
	if len(body) == 0 {
		return nil, nil
	}

	it, _, err := tx.WriteRequestBody(body)
	if err != nil {
		return nil, fmt.Errorf("write request body: %w", err)
	}

	return it, nil
}

// clientAddr the client of the request, RequestIP: the peer, or the
// client a trusted proxy names, so REMOTE_ADDR is the IP the secrules and
// the rate limits see. Its port is the one of the peer, 0 when a proxy
// forwarded the request.
func clientAddr(ctx szhttp.Context) (string, int) {
	client := bytesconv.B2s(ctx.RequestIP())

	peer, port, err := net.SplitHostPort(bytesconv.B2s(ctx.RemoteAddr()))
	if err != nil || peer != client {
		return client, 0
	}

	cport, _ := strconv.Atoi(port)

	return client, cport
}

func newTransaction(waf coraza.WAF, ctx szhttp.Request) types.Transaction {

	newTX := func(szhttp.Request) types.Transaction {
		return waf.NewTransaction()
	}

	if ctxWAF, ok := waf.(experimental.WAFWithOptions); ok {
		newTX = func(ctx szhttp.Request) types.Transaction {
			return ctxWAF.NewTransactionWithOptions(experimental.Options{
				Context: ctx.Context(),
			})
		}
	}

	return newTX(ctx)
}
