# XuiFactor 0.8.0 source/build status

This tree is the complete Go source for the 0.8.0 candidate. It is **not a locally compiled release binary**. The build host used to prepare this source has Go 1.23.2, while `go.mod` requires Go 1.25.0; fetching the Go toolchain was blocked by the build host's DNS/network restrictions.

The repository contains:

- the v0.7.0 engine codebase and its existing SQLite/PostgreSQL, backup/recovery, Master/Node counters and optional per-host Xray gRPC shim;
- `multi_inbound_policy=legacy_owner`, implemented in the policy decision path and tick/audit path;
- policy, tick and Master/Node scenario tests for the compatibility mode;
- CI and release workflows that use the Go version in `go.mod` and build Linux AMD64/ARM64 release archives.

Before installing this version on production servers, push the source to the engine repository and require the GitHub Actions CI and Release workflow to pass. The release workflow executes Go tests and package/install verification before publishing artifacts. Do not manually copy a 0.7.0 binary and rename it as 0.8.0.

## Important accounting semantics

`legacy_owner` restores v0.6-style **aggregated host accounting**. It picks one eligible owner by precedence and lowest rule ID, then applies that factor to the client's aggregate counters for that physical host. It does not split bytes by inbound.

For exact per-inbound accounting, enable the optional Xray gRPC shim on the physical host that owns those inbounds. A shim on a Master covers only Master-local Xray inbounds; it does not intercept remote Node Xray processes. Exact per-inbound accounting on a Node requires running XuiFactor locally on that Node with `factor_on_managed_node=true` and the shim enabled there, while preventing the Master from factoring the same Node traffic a second time. Version 0.8.0 does not introduce a centrally managed Node Agent/control plane.
