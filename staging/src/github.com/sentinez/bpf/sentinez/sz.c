/*
   Copyright 2025 Duc-Hung Ho

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

//go:build ignore

#include <linux/bpf.h>
#include <bpf/bpf_helpers.h>
#include <stdbool.h>

#include "sz_security.h"
#include "sz_monitor.h"

// sz_main drops the packets of the blocklist, and of the sources that flood
// the edge, before the kernel handles them.
SEC("xdp")
int sz_main(struct xdp_md *ctx)
{
    return security_rule_handler(ctx);
}

// sz_ingress and sz_egress count the bytes of the connections to the edge.
SEC("tcx/ingress")
int sz_ingress(struct __sk_buff *skb)
{
    return bandwidth_handler(skb, true);
}

SEC("tcx/egress")
int sz_egress(struct __sk_buff *skb)
{
    return bandwidth_handler(skb, false);
}

char LICENSE[] SEC("license") = "GPL";
