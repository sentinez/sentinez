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

#ifndef SZ_HELPER_H
#define SZ_HELPER_H

#include <linux/bpf.h>
#include <bpf/bpf_helpers.h>

// debug traces to /sys/kernel/tracing/trace_pipe, in a build with
// BPF2GO_CFLAGS=-DSZ_DEBUG only: a trace per packet slows them all down.
#ifdef SZ_DEBUG
#define debug(fmt, ...) \
    bpf_printk("[sz][%s:%d] " fmt, __FILE__, __LINE__, ##__VA_ARGS__)
#else
#define debug(fmt, ...) ((void)0)
#endif

// edge_port the port the edge serves, TCP and UDP, in host byte order; set
// before the programs are loaded.
volatile const __u16 edge_port = 443;

// What the counters map counts, by index.
enum counter_index {
    COUNTER_DROPPED = 0,   // packets of the blocklist and the bans
    COUNTER_UNTRACKED = 1, // packets of the connections not in flows
    COUNTER_MAX,
};

struct counter {
    __u64 packets;
    __u64 bytes;
};

struct {
    __uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
    __uint(max_entries, COUNTER_MAX);
    __type(key, __u32);
    __type(value, struct counter);
} counters SEC(".maps");

static __always_inline void count(__u32 index, __u64 packets, __u64 bytes)
{
    struct counter *c = bpf_map_lookup_elem(&counters, &index);
    if (!c)
        return;

    c->packets += packets;
    c->bytes += bytes;
}

#endif
