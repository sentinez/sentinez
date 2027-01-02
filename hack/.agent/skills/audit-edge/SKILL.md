---
name: audit-edge
description: Audit the Sentinez edge (szedge request path, memory store, WAF, CDN, limiter, router, engines) for bugs, resuming from _audit/edge/PROGRESS.md, and file a GitHub issue per confirmed finding. Use when asked to audit, re-audit or continue auditing the edge.
---

# Audit the edge

An audit is a run of **resumable** passes: each run reads the ledger, covers
new ground, files what it confirms, and leaves the ledger so the next run
starts where this one stopped. The ledger is `_audit/edge/PROGRESS.md`
(`_audit/` is gitignored, so the ledger is the only record of earlier runs).

## Steps

1. **Resume.** Read `_audit/edge/PROGRESS.md`. Note the commit of the last
   run, its **Next** list and the open findings. Without the file, start one
   from the layout in [Ledger](#ledger).
   Done when you know the last commit and the next areas.
2. **Diff.** `git log --oneline <last commit>..HEAD -- internal/dmz/dmzproxy/handlers
   internal/dmz/dmzproxy/memory internal/dmz/dmzproxy internal/dmz/dmzgrpc pkg/network pkg/apps/edge pkg/apps/dataplane pkg/challenge
   staging/src/github.com/sentinez/{core,contrib/httphz}`. Every
   `done` file that changed goes back to `partial`, and the changed code is
   audited first.
   Done when each changed file has a status again.
3. **Pick the scope**: the changed code, then the **Next** list in order. Size
   it to what you can read in full this run; an area you only skim stays
   `partial`, naming the parts you read.
4. **Read and hunt.** Read every file of the scope in full, following calls
   into other modules, and test each one against [Lenses](#lenses). Write a
   candidate down with its file:line, the input that triggers it and the
   wrong outcome.
   Done when every file of the scope is `done` or `partial` with its parts named.
5. **Confirm.** Each candidate needs evidence: a trace through the code a
   reviewer can follow, and, when cheap, a throwaway test (create it, run it,
   delete it; leave the tree as you found it). A candidate you cannot confirm
   goes to **Notes** with what is missing.
6. **Deduplicate.** `gh issue list --state all --limit 300` and
   `docs/12-known-issues.md`: a finding already filed gets the issue number,
   and a comment on the issue only if it adds evidence.
7. **File.** One issue per finding (see [Issues](#issues)). Creating issues
   is what the user asked for when they invoke this skill; closing or
   editing other issues is not, so ask first.
8. **Record.** Update the ledger: a row in **Runs**, the coverage statuses,
   the findings with their issue numbers, **Notes**, and a fresh **Next**.
   Add the filed bugs to `docs/12-known-issues.md` and `docs/vi/12-known-issues.md`
   (the next free id of their table: `L` logic, `S` security).
   Done when the ledger alone tells the next run what is covered and what is next.
9. **Report** to the user: the issues filed (number, one line each), the
   notes left unfiled, and the next areas.

## Lenses

Look for each class at every stage of the chain, on every engine:

- **Fail open.** A load error, a parse error, a nil store or an unexpected
  interruption status that lets a request through with less protection than
  configured (`internal/dmz/dmzproxy/memory/load.go` `load`, `Builder.Build` of
  `memory/space` and the `Build` of each part of a `Space`).
- **Unbounded.** A map, cache, buffer or goroutine whose size a client
  chooses: keyed by IP, query, header or path, with no cap or eviction. Or
  one a setting chooses, that the quota of its tenant (`space.Limits`) does not
  count.
- **Trust boundary.** Client-controlled input (headers, path, query, body,
  SNI, cookies, form fields) reaching a decision, a header, a redirect, a log
  or a generated config (SecLang from settings, Lua) without validation.
- **Parity.** `httpx.Context` (std, quic) and `httphz.Context` (Hertz) must
  agree: body limit, response hold, header timing, path normalization. A
  stage that works on one engine and not the other is a bug.
- **Timing.** What a stage does after `next` returns: on std/quic the
  response is usually sent already; on Hertz it is not.
- **Shared cache semantics.** CDN and pass cookies against what HTTP says a
  shared cache or a credential may do.
- **Lifecycle.** State rebuilt on every load (counters, connections,
  WAFs), state never removed on unload, goroutines without a stop.

## Issues

Title in conventional form, `fix(edge): …` or `security(edge): …`, stating
the wrong behaviour. Labels `bug,go,edge`. Body, in English:

```markdown
Found by the edge audit (`_audit/edge`), at `<commit>`.

## Problem
<file and function, the trigger, the wrong outcome; a table or snippet of
the confirming case>

## Expected | ## Fix
<the smallest change that removes the class of bug, and the test to add>
```

## Ledger

`_audit/edge/PROGRESS.md` sections: **Runs** (run, date, commit, scope,
issues), **Coverage** (area, files, `done` / `partial` / `todo`, run),
**Findings** (id `E<n>`, issue, severity, one-line summary), **Notes** (not
filed, why), **Next** (ordered areas for the next run, the riskiest first).
