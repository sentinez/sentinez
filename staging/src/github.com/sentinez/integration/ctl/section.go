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
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szdef/proxyconfig"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"google.golang.org/protobuf/proto"
)

var errNotFound = errors.New("not found")

// section a part of a setting the commands work on: a list of items, or
// one item, named by its section alone.
type section struct {
	// name of the section, item the one of an item of it
	name, item string
	// single a section of at most one item
	single bool
	// get and put the items of a setting
	get func(*edgepb.Setting) []proto.Message
	put func(*edgepb.Setting, []proto.Message)
	// parse an item
	parse func([]byte) (proto.Message, error)
	// toggle enables or disables an item; nil when it cannot be
	toggle func(m proto.Message, on bool)
}

// message *T, a message.
type message[T any] interface {
	*T
	proto.Message
}

// newSection the section whose items get returns and put sets; toggle may
// be nil.
func newSection[T any, M message[T]](name, item string,
	get func(*edgepb.Setting) []M, put func(*edgepb.Setting, []M),
	toggle func(m M, on bool)) section {
	s := section{
		name: name, item: item,
		get: func(st *edgepb.Setting) []proto.Message {
			var items []proto.Message
			for _, m := range get(st) {
				items = append(items, m)
			}

			return items
		},
		put: func(st *edgepb.Setting, items []proto.Message) {
			put(st, typed[M](items))
		},
		parse: func(data []byte) (proto.Message, error) {
			m := M(new(T))

			return m, proxyconfig.UnmarshalMessage(data, m)
		},
	}

	if toggle != nil {
		s.toggle = func(m proto.Message, on bool) {
			if t, ok := m.(M); ok {
				toggle(t, on)
			}
		}
	}

	return s
}

// typed the items that are an M: all of them, in the section of M.
func typed[M proto.Message](items []proto.Message) []M {
	list := make([]M, 0, len(items))
	for _, m := range items {
		if t, ok := m.(M); ok {
			list = append(list, t)
		}
	}

	return list
}

func statusOf(on bool) typepb.Status {
	if on {
		return typepb.Status_STATUS_ACTIVE
	}

	return typepb.Status_STATUS_DISABLE
}

// sections every section, in the order of the help.
func sections() []section {
	return append(securitySections(), append(deliverySections(),
		newSection("locations", "location",
			func(s *edgepb.Setting) []*edgepb.Location {
				return s.GetIngress().GetResource().GetLocations()
			},
			func(s *edgepb.Setting, l []*edgepb.Location) {
				if r := s.GetIngress().GetResource(); r != nil {
					r.Locations = l
				}
			}, nil),
		newSection("scripts", "script",
			func(s *edgepb.Setting) []*edgepb.Script {
				return s.GetScripting().GetScripts()
			},
			func(s *edgepb.Setting, l []*edgepb.Script) {
				s.Scripting = &edgepb.Scripting{Scripts: l}
			},
			func(m *edgepb.Script, on bool) { m.Disabled = !on }),
	)...)
}

func securitySections() []section {
	return []section{
		newSection("secrules", "secrule",
			func(s *edgepb.Setting) []*secpb.SecRule {
				return s.GetSecurity().GetSecrules()
			},
			func(s *edgepb.Setting, l []*secpb.SecRule) {
				securityOf(s).Secrules = l
			},
			func(m *secpb.SecRule, on bool) { m.Status = statusOf(on) }),
		newSection("limiters", "limiter",
			func(s *edgepb.Setting) []*secpb.RateLimit {
				return s.GetSecurity().GetLimiters()
			},
			func(s *edgepb.Setting, l []*secpb.RateLimit) {
				securityOf(s).Limiters = l
			},
			func(m *secpb.RateLimit, on bool) { m.Status = statusOf(on) }),
		rulesetSection(),
	}
}

func rulesetSection() section {
	s := newSection("ruleset", "ruleset",
		func(s *edgepb.Setting) []*secpb.Setting {
			if r := s.GetSecurity().GetRuleset(); r != nil {
				return []*secpb.Setting{r}
			}

			return nil
		},
		func(s *edgepb.Setting, l []*secpb.Setting) {
			securityOf(s).Ruleset = nil
			if len(l) > 0 {
				s.Security.Ruleset = l[0]
			}
		},
		func(m *secpb.Setting, on bool) { m.Status = statusOf(on) })
	s.single = true

	return s
}

func securityOf(s *edgepb.Setting) *edgepb.Security {
	if s.Security == nil {
		s.Security = &edgepb.Security{}
	}

	return s.Security
}

func deliverySections() []section {
	return []section{
		newSection("cdn", "cdn", cdnRules,
			func(s *edgepb.Setting, l []*deliveryrulepb.CDNRule) {
				d := deliveryOf(s)
				d.Cdn = nil
				for _, r := range l {
					d.Cdn = append(d.Cdn, &deliveryrulepb.CDN{Rule: r})
				}
			},
			func(m *deliveryrulepb.CDNRule, on bool) {
				m.Status = statusOf(on)
			}),
		newSection("trafficrules", "trafficrule",
			func(s *edgepb.Setting) []*deliveryrulepb.TrafficRule {
				return s.GetDelivery().GetTrafficRules()
			},
			func(s *edgepb.Setting, l []*deliveryrulepb.TrafficRule) {
				deliveryOf(s).TrafficRules = l
			},
			func(m *deliveryrulepb.TrafficRule, on bool) {
				m.Status = statusOf(on)
			}),
		newSection("waitingrooms", "waitingroom",
			func(s *edgepb.Setting) []*deliveryrulepb.WaitingRoomRule {
				return s.GetDelivery().GetWaitingRooms()
			},
			func(s *edgepb.Setting, l []*deliveryrulepb.WaitingRoomRule) {
				deliveryOf(s).WaitingRooms = l
			},
			func(m *deliveryrulepb.WaitingRoomRule, on bool) {
				m.Status = statusOf(on)
			}),
	}
}

func deliveryOf(s *edgepb.Setting) *edgepb.Delivery {
	if s.Delivery == nil {
		s.Delivery = &edgepb.Delivery{}
	}

	return s.Delivery
}

func cdnRules(s *edgepb.Setting) []*deliveryrulepb.CDNRule {
	return normalize.CDNRules(s.GetDelivery())
}

// find the index of the item ref names in items: by id, else by name; it
// fails for a name several have.
func (s section) find(items []proto.Message, ref string) (int, error) {
	if s.single {
		if len(items) == 0 {
			return 0, fmt.Errorf("%s: %w", s.item, errNotFound)
		}

		return 0, nil
	}

	var ids []string
	found := -1
	for i, m := range items {
		if itemId(m) == ref {
			return i, nil
		}

		if itemName(m) == ref {
			found = i
			ids = append(ids, itemId(m))
		}
	}

	switch {
	case ref == "" || len(ids) == 0:
		return 0, fmt.Errorf("%s %q: %w", s.item, ref, errNotFound)
	case len(ids) > 1:
		return 0, fmt.Errorf("%s %q: several have this name, give an id: %s",
			s.item, ref, strings.Join(ids, ", "))
	}

	return found, nil
}

// upsert puts m in st, in place of the item of its id, or of its name when
// it has no id, and reports whether it is a new one.
func (s section) upsert(st *edgepb.Setting, m proto.Message) (bool, error) {
	// the items are copied: put may hold them
	items := slices.Clone(s.get(st))

	ref := itemId(m)
	if ref == "" {
		ref = itemName(m)
	}
	if ref == "" && !s.single {
		return false, fmt.Errorf("the %s has neither id nor name", s.item)
	}

	i, err := s.find(items, ref)
	if err != nil && !errors.Is(err, errNotFound) {
		return false, err
	}

	created := err != nil
	if created {
		items = append(items, m)
	} else {
		keepId(m, items[i])
		items[i] = m
	}
	s.put(st, items)

	return created, nil
}

// remove the item ref names from st.
func (s section) remove(st *edgepb.Setting, ref string) error {
	items := slices.Clone(s.get(st))

	i, err := s.find(items, ref)
	if err != nil {
		return err
	}
	s.put(st, slices.Delete(items, i, i+1))

	return nil
}

// itemId the id of an item; the one of a location is its path.
func itemId(m proto.Message) string {
	switch t := m.(type) {
	case *edgepb.Location:
		return t.GetLocation()
	case interface{ GetId() string }:
		return t.GetId()
	}

	return ""
}

func itemName(m proto.Message) string {
	if t, ok := m.(interface{ GetName() string }); ok {
		return t.GetName()
	}

	return ""
}

// keepId gives m the id of old when it has none.
func keepId(m, old proto.Message) {
	fd := m.ProtoReflect().Descriptor().Fields().ByName("id")
	if fd == nil || itemId(m) != "" {
		return
	}

	m.ProtoReflect().Set(fd, old.ProtoReflect().Get(fd))
}

// table the items of the section.
func (s section) table(items []proto.Message) *table {
	if s.name == "locations" {
		return locationTable(items)
	}

	t := newTable("ID", "NAME", "STATUS", "PRIORITY")
	for _, m := range items {
		priority := ""
		if p, ok := m.(interface{ GetPriority() int32 }); ok {
			priority = strconv.Itoa(int(p.GetPriority()))
		}
		t.add(itemId(m), itemName(m), itemStatus(m), priority)
	}

	return t
}

func itemStatus(m proto.Message) string {
	switch t := m.(type) {
	case interface{ GetStatus() typepb.Status }:
		return enumText(t.GetStatus(), "STATUS_")
	case interface{ GetDisabled() bool }:
		return enumText(statusOf(!t.GetDisabled()), "STATUS_")
	}

	return ""
}

func locationTable(items []proto.Message) *table {
	t := newTable("LOCATION", "REWRITE", "UPSTREAMS")
	for _, m := range items {
		l, ok := m.(*edgepb.Location)
		if !ok {
			continue
		}

		var upstreams []string
		for _, u := range l.GetProxyPass() {
			upstreams = append(upstreams, enumText(u.GetProtocol(),
				"PROXY_PROTOCOL_")+"://"+u.GetServer())
		}
		t.add(l.GetLocation(), l.GetProxyRewrite(), join(upstreams))
	}

	return t
}
