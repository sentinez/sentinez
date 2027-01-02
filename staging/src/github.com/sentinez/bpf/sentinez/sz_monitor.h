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

#ifndef SZ_MONITOR_H
#define SZ_MONITOR_H

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/in.h>
#include <linux/ip.h>
#include <linux/ipv6.h>
#include <linux/tcp.h>
#include <linux/udp.h>
#include <bpf/bpf_endian.h>
#include <bpf/bpf_helpers.h>

#include "sz_helper.h"
#include "sz_security.h"

// idle_ns how long a client sends and gets nothing before its address may be
// of another connection. Set before the programs are loaded.
volatile const __u64 idle_ns = 180 * SECOND_NS;

// flow_key a connection to the edge: the end of the client. The address of
// the edge is left out, the edge may know another one (DNAT).
struct flow_key {
    __u8 addr[16]; // IPv4 as ::ffff:a.b.c.d
    __be16 port;   // network byte order
    __u8 proto;    // IPPROTO_TCP or IPPROTO_UDP
    __u8 pad;
};

// flow_stats the IP packets of a connection, from (in) and to (out) the
// client, headers included.
struct flow_stats {
    __u64 bytes_in;
    __u64 bytes_out;
    __u64 packets_in;
    __u64 packets_out;
};

// pending_flow what a connection no edge told carried, and the time of its
// last packet, of the monotonic clock.
struct pending_flow {
    struct flow_stats stats;
    __u64 last;
};

// flows the connections whose domain is known. Only user space adds to it,
// so a flood of connections evicts none.
struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 262144);
    __uint(map_flags, BPF_F_NO_PREALLOC);
    __type(key, struct flow_key);
    __type(value, struct flow_stats);
} flows SEC(".maps");

// pending the others: what a connection sent before the edge told its
// domain, moved to flows then. The stats of an entry idle for idle_ns are of
// a connection that closed: no one's.
struct {
    __uint(type, BPF_MAP_TYPE_LRU_HASH);
    __uint(max_entries, 65536);
    __type(key, struct flow_key);
    __type(value, struct pending_flow);
} pending SEC(".maps");

// packet what the monitor reads of a packet.
struct packet {
    struct flow_key key;
    __u32 headers; // bytes of the IP and TCP or UDP headers
    __u32 len;     // bytes of the IP packet, as its header tells
};

// parse_ip fills the client address (the source when in), the protocol and
// the lengths of p; the offset of the TCP or UDP header, 0 when there is
// none.
static __always_inline __u32 parse_ip(struct __sk_buff *skb,
                                      struct packet *p, bool in)
{
    if (skb->protocol == bpf_htons(ETH_P_IP)) {
        struct iphdr ip;
        if (bpf_skb_load_bytes(skb, ETH_HLEN, &ip, sizeof(ip)) < 0)
            return 0;

        // the next fragments of a packet have no port
        if (ip.ihl < 5 || (ip.frag_off & bpf_htons(IP_OFFSET_MASK)))
            return 0;

        p->key.addr[10] = 0xff;
        p->key.addr[11] = 0xff;
        __builtin_memcpy(&p->key.addr[12], in ? &ip.saddr : &ip.daddr, 4);
        p->key.proto = ip.protocol;
        p->headers = ip.ihl * 4;
        p->len = bpf_ntohs(ip.tot_len);

        return ETH_HLEN + p->headers;
    }

    if (skb->protocol == bpf_htons(ETH_P_IPV6)) {
        struct ipv6hdr ip6;
        if (bpf_skb_load_bytes(skb, ETH_HLEN, &ip6, sizeof(ip6)) < 0)
            return 0;

        __builtin_memcpy(p->key.addr, in ? &ip6.saddr : &ip6.daddr, 16);
        p->key.proto = ip6.nexthdr;
        p->headers = sizeof(ip6);
        p->len = sizeof(ip6) + bpf_ntohs(ip6.payload_len);

        return ETH_HLEN + sizeof(ip6);
    }

    return 0;
}

// parse_ports reads the header at off: whether the packet is one between a
// client and the edge.
static __always_inline bool parse_ports(struct __sk_buff *skb,
                                        struct packet *p, __u32 off, bool in)
{
    __be16 source, dest;

    if (p->key.proto == IPPROTO_TCP) {
        struct tcphdr tcp;
        if (bpf_skb_load_bytes(skb, off, &tcp, sizeof(tcp)) < 0)
            return false;

        source = tcp.source;
        dest = tcp.dest;
        p->headers += tcp.doff * 4;
    } else if (p->key.proto == IPPROTO_UDP) {
        struct udphdr udp;
        if (bpf_skb_load_bytes(skb, off, &udp, sizeof(udp)) < 0)
            return false;

        source = udp.source;
        dest = udp.dest;
        p->headers += sizeof(udp);
    } else {
        return false;
    }

    p->key.port = in ? source : dest;

    return (in ? dest : source) == bpf_htons(edge_port);
}

static __always_inline void add(struct flow_stats *s, __u64 packets,
                                __u64 bytes, bool in)
{
    if (in) {
        __sync_fetch_and_add(&s->packets_in, packets);
        __sync_fetch_and_add(&s->bytes_in, bytes);
    } else {
        __sync_fetch_and_add(&s->packets_out, packets);
        __sync_fetch_and_add(&s->bytes_out, bytes);
    }
}

// pending_of the pending stats of key, from zero when they are of an earlier
// connection; NULL when there is no room.
static __always_inline struct flow_stats *pending_of(struct flow_key *key)
{
    __u64 now = bpf_ktime_get_ns();

    // signed: another CPU may have set a last after now
    struct pending_flow *p = bpf_map_lookup_elem(&pending, key);
    if (!p || (__s64)(now - p->last) >= (__s64)idle_ns) {
        struct pending_flow fresh = {.last = now};
        bpf_map_update_elem(&pending, key, &fresh, p ? BPF_ANY : BPF_NOEXIST);

        p = bpf_map_lookup_elem(&pending, key);
        if (!p)
            return NULL;
    }

    p->last = now;

    return &p->stats;
}

// bandwidth_handler counts the packets of skb in the flow of its client. It
// runs in TC, not in XDP: it sees both directions, only what the blocklist
// let in, and how many packets the kernel merged in skb (GRO, GSO).
static __always_inline int bandwidth_handler(struct __sk_buff *skb, bool in)
{
    struct packet p = {};

    __u32 off = parse_ip(skb, &p, in);
    if (!off || !parse_ports(skb, &p, off, in))
        return TCX_NEXT;

    // the length of the IP header leaves out the padding of short frames;
    // merged packets had each their headers on the wire
    __u64 packets = 1;
    __u64 bytes = p.len;
    if (skb->gso_segs > 1) {
        packets = skb->gso_segs;
        bytes = skb->len - ETH_HLEN + (packets - 1) * p.headers;
    }

    struct flow_stats *s = bpf_map_lookup_elem(&flows, &p.key);
    if (s) {
        add(s, packets, bytes, in);
        return TCX_NEXT;
    }

    debug("untracked: port=%d bytes=%llu", bpf_ntohs(p.key.port), bytes);
    count(COUNTER_UNTRACKED, packets, bytes);

    s = pending_of(&p.key);
    if (s)
        add(s, packets, bytes, in);

    return TCX_NEXT;
}

#endif
