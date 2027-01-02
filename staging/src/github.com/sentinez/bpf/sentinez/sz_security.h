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

#ifndef SZ_SECURITY_H
#define SZ_SECURITY_H

#include <linux/bpf.h>
#include <linux/if_ether.h>
#include <linux/in.h>
#include <linux/ip.h>
#include <linux/ipv6.h>
#include <linux/tcp.h>
#include <linux/udp.h>
#include <stdbool.h>
#include <bpf/bpf_endian.h>
#include <bpf/bpf_helpers.h>

#include "sz_helper.h"

#define IP_OFFSET_MASK 0x1fff
#define SECOND_NS 1000000000ULL
#define VLAN_TAGS 2 // the most a frame has (802.1ad), before its IP header
#define QUIC_V2 0x6b3343cf

// The most packets, and new connections (a TCP SYN, a QUIC Initial), a source
// sends to edge_port in a second; past one it is banned for flood_ban_ns.
// 0: no limit. Set before the programs are loaded.
volatile const __u32 flood_packets = 0;
volatile const __u32 flood_connections = 0;
volatile const __u64 flood_ban_ns = 0;

// Why a source is banned.
enum ban_cause {
    BAN_PACKETS = 1,
    BAN_CONNECTIONS = 2,
};

// source_key an address, IPv4 as ::ffff:a.b.c.d.
struct source_key {
    __u8 addr[16];
};

struct prefix_key {
    __u32 prefixlen; // of addr: 96 more than the one of an IPv4 network
    __u8 addr[16];
};

// ban of a source, until a time of the monotonic clock, with the packets
// dropped since.
struct ban {
    __u64 since;
    __u64 until;
    __u64 packets;
    __u64 bytes;
    __u32 cause;
    __u32 pad;
};

// source_rate what a source sent since start, for a second.
struct source_rate {
    __u64 start;
    __u32 packets;
    __u32 connections;
};

// blocklist the networks user space blocks, with the packets dropped of each.
struct {
    __uint(type, BPF_MAP_TYPE_LPM_TRIE);
    __uint(max_entries, 65536);
    __uint(map_flags, BPF_F_NO_PREALLOC);
    __type(key, struct prefix_key);
    __type(value, struct counter);
} blocklist SEC(".maps");

// allowlist the networks never dropped, whatever the blocklist and the bans.
struct {
    __uint(type, BPF_MAP_TYPE_LPM_TRIE);
    __uint(max_entries, 1024);
    __uint(map_flags, BPF_F_NO_PREALLOC);
    __type(key, struct prefix_key);
    __type(value, __u8);
} allowlist SEC(".maps");

// bans and rates are LRU: a flood of many sources recycles their entries
// instead of filling them.
struct {
    __uint(type, BPF_MAP_TYPE_LRU_HASH);
    __uint(max_entries, 65536);
    __type(key, struct source_key);
    __type(value, struct ban);
} bans SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_LRU_HASH);
    __uint(max_entries, 262144);
    __type(key, struct source_key);
    __type(value, struct source_rate);
} rates SEC(".maps");

// vlan_tag what follows the ethertype of a tagged frame.
struct vlan_tag {
    __be16 tci;
    __be16 proto; // the ethertype of what comes next
};

// source what the firewall reads of a packet.
struct source {
    struct prefix_key net; // the whole address
    struct source_key key; // the address, or the /64 of an IPv6 one
    __u64 bytes;           // of the IP packet
    bool to_edge;          // a TCP or UDP packet to edge_port
    bool opens;            // and one that opens a connection
};

// is_initial whether a UDP payload begins with an Initial of QUIC, the packet
// that opens a connection: a long header, whose type 0 it is, but in
// version 2, where it is type 1 (RFC 9369).
static __always_inline bool is_initial(__u8 *payload, void *data_end)
{
    if ((void *)(payload + 5) > data_end)
        return false;

    __u32 version = (__u32)payload[1] << 24 | (__u32)payload[2] << 16 |
                    (__u32)payload[3] << 8 | payload[4];

    return (payload[0] & 0xf0) == (version == QUIC_V2 ? 0xd0 : 0xc0);
}

// parse_transport reads the TCP or UDP header at l4.
static __always_inline void parse_transport(struct source *s, void *l4,
                                            void *data_end, __u8 proto)
{
    if (proto == IPPROTO_TCP) {
        struct tcphdr *tcp = l4;
        if ((void *)(tcp + 1) > data_end)
            return;

        s->to_edge = tcp->dest == bpf_htons(edge_port);
        s->opens = tcp->syn && !tcp->ack;
    } else if (proto == IPPROTO_UDP) {
        struct udphdr *udp = l4;
        if ((void *)(udp + 1) > data_end)
            return;

        s->to_edge = udp->dest == bpf_htons(edge_port);
        s->opens = is_initial((void *)(udp + 1), data_end);
    }
}

// skip_vlan moves next, what follows the Ethernet header, past the VLAN tags
// the driver left in the frame: the ethertype of what is there.
static __always_inline __be16 skip_vlan(void **next, void *data_end,
                                        __be16 proto)
{
    for (int i = 0; i < VLAN_TAGS; i++) {
        struct vlan_tag *tag = *next;
        if (proto != bpf_htons(ETH_P_8021Q) &&
            proto != bpf_htons(ETH_P_8021AD))
            break;

        if ((void *)(tag + 1) > data_end)
            return 0;

        proto = tag->proto;
        *next = tag + 1;
    }

    return proto;
}

// parse_source fills s, false for a packet that is not of IP.
static __always_inline bool parse_source(struct xdp_md *ctx, struct source *s)
{
    void *data = (void *)(long)ctx->data;
    void *data_end = (void *)(long)ctx->data_end;

    struct ethhdr *eth = data;
    if ((void *)(eth + 1) > data_end)
        return false;

    void *next = eth + 1;
    __be16 proto = skip_vlan(&next, data_end, eth->h_proto);

    s->net.prefixlen = 128;

    if (proto == bpf_htons(ETH_P_IP)) {
        struct iphdr *ip = next;
        if ((void *)(ip + 1) > data_end)
            return false;

        s->net.addr[10] = 0xff;
        s->net.addr[11] = 0xff;
        __builtin_memcpy(&s->net.addr[12], &ip->saddr, 4);
        __builtin_memcpy(s->key.addr, s->net.addr, 16);
        s->bytes = bpf_ntohs(ip->tot_len);

        // the next fragments of a packet have no port
        if (ip->ihl >= 5 && !(ip->frag_off & bpf_htons(IP_OFFSET_MASK)))
            parse_transport(s, (void *)ip + ip->ihl * 4, data_end,
                            ip->protocol);

        return true;
    }

    if (proto == bpf_htons(ETH_P_IPV6)) {
        struct ipv6hdr *ip6 = next;
        if ((void *)(ip6 + 1) > data_end)
            return false;

        // a client has the whole /64 to send from
        __builtin_memcpy(s->net.addr, &ip6->saddr, 16);
        __builtin_memcpy(s->key.addr, &ip6->saddr, 8);
        s->bytes = sizeof(*ip6) + bpf_ntohs(ip6->payload_len);

        parse_transport(s, ip6 + 1, data_end, ip6->nexthdr);

        return true;
    }

    return false;
}

// flooding counts the packet of s: the ban_cause once its source sent too
// many this second, else 0.
static __always_inline __u32 flooding(struct source *s, __u64 now)
{
    struct source_rate *r = bpf_map_lookup_elem(&rates, &s->key);
    if (!r || now - r->start >= SECOND_NS) {
        struct source_rate first = {
            .start = now,
            .packets = 1,
            .connections = s->opens,
        };
        bpf_map_update_elem(&rates, &s->key, &first, BPF_ANY);

        return 0;
    }

    __sync_fetch_and_add(&r->packets, 1);
    if (s->opens)
        __sync_fetch_and_add(&r->connections, 1);

    if (flood_connections && r->connections > flood_connections)
        return BAN_CONNECTIONS;
    if (flood_packets && r->packets > flood_packets)
        return BAN_PACKETS;

    return 0;
}

// blocked whether the packet of s is of a blocked network or a banned
// source, counted there then.
static __always_inline bool blocked(struct source *s)
{
    struct counter *c = bpf_map_lookup_elem(&blocklist, &s->net);
    if (c) {
        __sync_fetch_and_add(&c->packets, 1);
        __sync_fetch_and_add(&c->bytes, s->bytes);

        return true;
    }

    if (!flood_packets && !flood_connections)
        return false;

    __u64 now = bpf_ktime_get_ns();

    struct ban *b = bpf_map_lookup_elem(&bans, &s->key);
    if (b && now < b->until) {
        __sync_fetch_and_add(&b->packets, 1);
        __sync_fetch_and_add(&b->bytes, s->bytes);

        return true;
    }

    // the other ports are not of the edge: what an upstream answers comes
    // to them, from one address too
    if (!s->to_edge)
        return false;

    __u32 cause = flooding(s, now);
    if (!cause)
        return false;

    struct ban ban = {
        .since = now,
        .until = now + flood_ban_ns,
        .packets = 1,
        .bytes = s->bytes,
        .cause = cause,
    };
    bpf_map_update_elem(&bans, &s->key, &ban, BPF_ANY);

    return true;
}

// security_rule_handler drops the packets of the blocked networks and of the
// sources that flood the edge, except those of the allowlist.
static __always_inline int security_rule_handler(struct xdp_md *ctx)
{
    struct source s = {};
    if (!parse_source(ctx, &s))
        return XDP_PASS;

    if (bpf_map_lookup_elem(&allowlist, &s.net) || !blocked(&s))
        return XDP_PASS;

    debug("dropped: %pI6", s.net.addr);
    count(COUNTER_DROPPED, 1, s.bytes);

    return XDP_DROP;
}

#endif
