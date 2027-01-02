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
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	_sourceFile    = edgepb.SettingSource_SETTING_SOURCE_FILE
	_sourceCtl     = edgepb.SettingSource_SETTING_SOURCE_CTL
	_sourceCentral = edgepb.SettingSource_SETTING_SOURCE_CENTRALDATA
)

// _changeRetries how often a change of an item is made again on the setting
// another client wrote meanwhile, and _changeBackoff the longest it waits
// before the first of them, at random, so that clients part.
const (
	_changeRetries = 8
	_changeBackoff = 20 * time.Millisecond
)

var errCentral = errors.New("the database holds this resource: change it " +
	"in the console")

// errDeleting a change would bring back what was deleted.
var errDeleting = errors.New("deleted, and the edge has not applied it " +
	"yet: try again, or apply a whole setting")

type (
	getRequest  = edgepb.GetSettingRequest
	getResponse = edgepb.GetSettingResponse
	edgeClient  = edgepb.SentinezEdgeServiceClient
)

// fetch the setting of resource, an id, a namespace or a domain, of the
// tenant of the flags.
func (a *app) fetch(ctx context.Context, resource string,
) (*getResponse, error) {
	resp, err := read(ctx, a.client, edgeClient.GetSetting,
		&getRequest{Resource: resource})
	if err != nil {
		return nil, err
	}

	held := resp.GetSummary().GetTenantId()
	if a.tenant != "" && held != a.tenant {
		return nil, fmt.Errorf("%s is of the tenant %q, not %q", resource,
			held, a.tenant)
	}

	return resp, nil
}

// writable fetches the setting of resource to change it.
func (a *app) writable(ctx context.Context, resource string,
) (*getResponse, error) {
	resp, err := a.fetch(ctx, resource)
	if err != nil {
		return nil, err
	}

	if resp.GetSummary().GetSource() == _sourceCentral {
		return nil, fmt.Errorf("%s: %w", resource, errCentral)
	}

	return resp, nil
}

// editable is writable to change a part of the setting, which must not be one
// szctl deleted and the edge still serves.
func (a *app) editable(ctx context.Context, resource string,
) (*getResponse, error) {
	resp, err := a.writable(ctx, resource)
	if err != nil {
		return nil, err
	}

	s := resp.GetSummary()
	if s.GetSource() == _sourceCtl && s.GetRevision() == 0 &&
		s.GetState() == edgepb.SettingState_SETTING_STATE_PENDING {
		return nil, fmt.Errorf("%s: %w", resource, errDeleting)
	}

	return resp, nil
}

// managed the setting szctl stored for resource, even one the database
// shadows, which would be served again once the console deletes its own.
func (a *app) managed(ctx context.Context, resource string,
) (*edgepb.SettingSummary, error) {
	resp, err := read(ctx, a.client, edgeClient.ListSettings,
		&edgepb.ListSettingsRequest{TenantId: a.tenant})
	if err != nil {
		return nil, err
	}

	for _, key := range []func(*edgepb.SettingSummary) string{
		(*edgepb.SettingSummary).GetResourceId,
		(*edgepb.SettingSummary).GetNamespace,
		(*edgepb.SettingSummary).GetDomain,
	} {
		for _, s := range resp.GetSettings() {
			if s.GetSource() == _sourceCtl && key(s) == resource {
				return s, nil
			}
		}
	}

	if _, err := a.writable(ctx, resource); err != nil {
		return nil, err
	}

	return nil, fmt.Errorf("%s comes from proxy.yaml: remove it there",
		resource)
}

// revisionOf the revision a write over resp expects: 0 for a setting szctl
// does not manage yet.
func revisionOf(resp *getResponse) uint64 {
	if resp.GetSummary().GetSource() != _sourceCtl {
		return 0
	}

	return resp.GetManaged().GetRevision()
}

func (a *app) put(ctx context.Context, setting *edgepb.Setting,
	revision uint64, dryRun bool) (*edgepb.PutSettingResponse, error) {
	return write(ctx, a.client, edgeClient.PutSetting,
		&edgepb.PutSettingRequest{
			Setting: setting, ExpectedRevision: revision, DryRun: dryRun,
		})
}

// change writes the setting of resource once fn changed it, on the setting
// another client wrote if one does meanwhile.
func (a *app) change(cmd *cobra.Command, resource string,
	fn func(*edgepb.Setting) error) (*edgepb.PutSettingResponse, error) {
	ctx := cmd.Context()

	for try := 1; ; try++ {
		cur, err := a.editable(ctx, resource)
		if err != nil {
			return nil, err
		}

		setting := cur.GetManaged().GetSetting()
		if err := fn(setting); err != nil {
			return nil, err
		}

		resp, err := a.put(ctx, setting, revisionOf(cur), false)
		if status.Code(err) == codes.Aborted && try < _changeRetries {
			err = sleep(ctx, rand.N(time.Duration(try)*_changeBackoff))
			if err != nil {
				return nil, err
			}

			continue
		}
		if err == nil {
			noteTakeover(cmd, cur, resp)
		}

		return resp, err
	}
}

// noteTakeover tells that the setting of proxy.yaml is no longer served.
func noteTakeover(cmd *cobra.Command, before *getResponse,
	resp *edgepb.PutSettingResponse) {
	if before.GetSummary().GetSource() == _sourceFile && !resp.GetUnchanged() {
		note(cmd, "szctl now manages %s: the edges serve this setting in "+
			"place of the one of proxy.yaml",
			nameOf(resp.GetManaged().GetSetting()))
	}
}

// nameOf how the output names a setting.
func nameOf(s *edgepb.Setting) string {
	r := s.GetIngress().GetResource()

	return cmp.Or(r.GetNamespace(), r.GetDomain(), r.GetId())
}

// waiter the --wait flags of the commands that write.
type waiter struct {
	enabled bool
	timeout time.Duration
}

func (w *waiter) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&w.enabled, "wait", false,
		"wait until every endpoint loaded the change")
	cmd.Flags().DurationVar(&w.timeout, "wait-timeout",
		_defaultWaitTimeout, "longest --wait waits")
}

// written waits until every endpoint serves the setting resp wrote.
func (a *app) written(ctx context.Context, w waiter,
	resp *edgepb.PutSettingResponse) error {
	m := resp.GetManaged()

	return a.wait(ctx, w, m.GetSetting().GetIngress().GetResource().GetId(),
		func(got *getResponse, err error) (bool, error) {
			if err != nil {
				return false, err
			}

			return isLoaded(got.GetSummary(), m.GetRevision())
		})
}

// isLoaded reports whether the edge of s loaded revision; it fails when the
// edge will not.
func isLoaded(s *edgepb.SettingSummary, revision uint64) (bool, error) {
	if s.GetSource() == _sourceCentral {
		return false, errCentral
	}

	if s.GetSource() != _sourceCtl || s.GetRevision() < revision {
		return false, nil
	}

	switch s.GetState() {
	case edgepb.SettingState_SETTING_STATE_LOADED:
		return true, nil
	case edgepb.SettingState_SETTING_STATE_REJECTED,
		edgepb.SettingState_SETTING_STATE_WAITING,
		edgepb.SettingState_SETTING_STATE_SHADOWED:
		return false, fmt.Errorf("the setting is stored but not served, "+
			"%s: %s", enumText(s.GetState(), "SETTING_STATE_"), s.GetError())
	default:
		return false, nil
	}
}

// deleted waits until no endpoint serves the setting szctl had for id.
func (a *app) deleted(ctx context.Context, w waiter, id string) error {
	return a.wait(ctx, w, id, func(got *getResponse, err error) (bool,
		error) {
		if status.Code(err) == codes.NotFound {
			return true, nil
		}

		return got.GetSummary().GetSource() != _sourceCtl && err == nil, err
	})
}

// wait asks each endpoint for resource until done says so; an edge that is
// down is asked again.
func (a *app) wait(ctx context.Context, w waiter, resource string,
	done func(*getResponse, error) (bool, error)) error {
	if !w.enabled {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	for _, e := range a.client.endpoints {
		if err := a.waitOne(ctx, e, resource, done); err != nil {
			return err
		}
	}

	return nil
}

func (a *app) waitOne(ctx context.Context, e endpoint, resource string,
	done func(*getResponse, error) (bool, error)) error {
	for {
		ok, err := done(call(ctx, a.client, e, edgeClient.GetSetting,
			&getRequest{Resource: resource}))
		if ok {
			return nil
		}

		if ctx.Err() == nil && err != nil && !isDown(err) {
			return fmt.Errorf("wait: %s: %w", e.addr, err)
		}

		if sleep(ctx, a.poll) != nil {
			return fmt.Errorf("wait: %s did not load the change in time: "+
				"it is stored, and loads once the edge receives it", e.addr)
		}
	}
}
