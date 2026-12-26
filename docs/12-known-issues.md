# 12. Known issues

This list was compiled while reading the code at commit `47e5f876` and
reviewed again at `d64307d3`, `83b43464` and, for the edge, `0fe7512e`. Each entry gives the location and the
consequence so it can be turned into an issue. Entries marked *(needs
verification)* are inferred from the code and have not been reproduced.
Remove an entry once it is fixed.

## 12.1 Logic bugs (affect behavior)

Every entry listed here so far is fixed.

## 12.2 Security

| # | Location | Problem |
|---|---|---|
| S34 ([#672](https://github.com/sentinez/sentinez/issues/672)) | [pkg/apps/gateway/realtime/handlers/realtime.go](../pkg/apps/gateway/realtime/handlers/realtime.go) `handle` | The WebSocket gateway does not authenticate its clients: outside of a browser, anyone who reaches the port reads every message and sends some under any name |

## 12.3 Unfinished features

- [#393](https://github.com/sentinez/sentinez/issues/393) A standalone edge gets no control plane changes: they reach the
  edge only through `szcentraldata`, which the zone leader of a clustered
  edge follows (Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Otherwise the
  edge reads `proxy.yaml` once at startup and never reloads it.
- [#396](https://github.com/sentinez/sentinez/issues/396) [deploy/docker/docker-compose.yaml](../deploy/docker/docker-compose.yaml)
  creates the event topics with 3 partitions and disables topic auto-create,
  so the producer's `DefaultTopicPartitions` (6) never applies in that
  setup.
- [#398](https://github.com/sentinez/sentinez/issues/398) The zone leader writes the zone status
  (`sentinez/dmz/edge/zone/<zone>/status`) and follows centraldata; nothing
  reads the status.
- [#401](https://github.com/sentinez/sentinez/issues/401) `pkg/szstorage/dbx/platform/clickhouse` is an empty
  package; `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` are declared but unused.
- [#402](https://github.com/sentinez/sentinez/issues/402) `DataPlaneService` has no handler.
- [#405](https://github.com/sentinez/sentinez/issues/405) IAM: a user who signed up with a passkey cannot add a password
  (there is no "link" RPC for `LOCAL`). The other way works: the account
  settings page of the console adds a passkey (`PasskeyLink()`).
- [#521](https://github.com/sentinez/sentinez/issues/521) IAM: a user cannot change their email. `UpdateUser` only renames the
  user; a change of email needs a confirmation link sent to the new address,
  then the user and its accounts updated in one transaction.

## 12.4 Release and tooling

These were found while preparing 0.0.1 ([13-release.md](13-release.md)).
R1 blocks the release.

| # | Location | Problem |
|---|---|---|
| R1 ([#383](https://github.com/sentinez/sentinez/issues/383)) | `go.mod` of the modules under `staging/` | The modules require each other at `v0.0.1`, which is not tagged yet. Go ignores the `replace` of a dependency, so `go get` of these modules fails outside the repo until the tags of 13.2 are pushed |
| R4 ([#386](https://github.com/sentinez/sentinez/issues/386)) | `cmd/sz*/Makefile`, `sz.<svc>.image.build` | Images are only tagged `$(TAG):latest`; a versioned tag has to be added by hand with `docker tag` |
