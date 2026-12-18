# Solovey Node

This repository contains independent conformance and shared-library qualification for Solovey Node integrations. It exercises management commands, owner references, evidence and host-local algorithms using deterministic fixtures. It currently provides a test harness without a production agent, listener, database or remote transport.

## Shared sources

- [Solovey Contracts](https://github.com/AviaryDevs/solovey-contracts) owns the `solovey.management/v1` schema, codec, generator and 115 golden management cases.
- [Solovey Host](https://github.com/AviaryDevs/solovey-host) provides Local Host/Network Identity algorithms, declared component descriptors and capabilities, scheduled-job cancellation/drain and scoped secret/operation-reference values. Neutral audit and observation projections retain their existing JSON representation.
- [Solovey Platform](https://github.com/AviaryDevs/solovey-platform) supplies read-only Linux observations and admitted operation dispatch. The dispatcher witness uses a private test journal, without any socket or privileged service. [Solovey Runtime](https://github.com/AviaryDevs/solovey-runtime) supplies the real network plan, candidate fence, rollback checks and embedded Core lifecycle. Both are independently resolved from each build's selected module file and checked against its sums.
- [Observability Extra](https://github.com/AviaryDevs/solovey-component-observability-extra) supplies the accepted real sampling Component lifecycle for finite fixture execution. Its immutable source is recorded in `host/COMPONENT_PIN.json`.

Immutable module versions, source commits and normal Go checksums are recorded in `contracts/PIN.json` and `host/PIN.json`. The harness calls those public packages directly. Read-only fixtures are verified against the resolved modules; no Panel private implementation is imported.

## Development

Use Go 1.26.11, Node 24.16.0, `GOWORK=off`, and a C compiler for the race
detector. The provider matrix in [conformance CI](.github/workflows/conformance.yml)
is the exact command reference. For example, in a Bash shell:

```text
node scripts/verify-pin.mjs
node scripts/verify-host-pin.mjs
node scripts/verify-component-pin.mjs
node scripts/verify-shared-sources.mjs
node --test scripts/*.test.mjs
tags=with_quic,with_grpc,with_utls,with_acme,with_gvisor,with_tailscale
go test -mod=readonly -race -count=1 -tags "$tags" ./...
go test -mod=readonly -race -count=1 -tags "$tags,with_observability_extra" ./...
```

The management fixtures cover strict shapes, digest validation, grant/revision binding, replay, ambiguous delivery, owner scope, masked SecretRef and unavailable capabilities. Network fixtures cover canonical JSON, stale and future evidence, invalid authority, oversized collections, unknown facts, address scopes and revision determinism. Additional public-library tests exercise real cancellation/drain with injected owner admission, declared-port rejection, owner/intent/operation denial and 13 canonical neutral values.

Harness code imports only the public packages and standard libraries needed by these tests. It may not create its own network services, use SQL or shell commands, or acquire Panel libraries, production directories or daemon entrypoints. `net/netip` is used only for address parsing and classification. The Core owner itself exercises its existing ephemeral loopback control listener.

The shared scheduled-job contract uses the existing `github.com/robfig/cron/v3` v3.0.1 dependency. The harness creates no scheduler or recurring work; its tests run finite jobs with explicit cancellation and deadlines.

The runtime-selection tests use the shared versions listed in the verified
Host and Contracts pins. They call the same `coreruntime.Select` source
used by Panel Local Host. Deterministic adapters supply provider observations,
bounded member effects and the existing owner lease. Fixtures exercise explicit
Host/resource/provider identity, expected runtime generation, authorization
denial, unknown capabilities, concurrent duplicate apply, cancellation,
verification, before-image recovery and AMBIGUOUS/UNKNOWN results. They do not
copy the shared apply algorithm or establish actual Node data-plane capability.
Separate Core cases prepare desired rows through the same `config/candidate`,
`config/entityprojection` and linked-provider `core/configcheck` as Panel.
An in-memory source proves that an unavailable group is omitted and a reference
to it fails before rendering, without changing desired state. Other cases read a live
provider group, apply and remove a local outbound, recover a failed partial
application under the shared restart manager, and reject a stale generation after recovery. They
run against both immutable Core providers, with no data-plane traffic.
Typed inbound and failover witnesses use bounded fixture ports. They verify
digest matching and redaction, selected-member changes, and the all-down edge
without admitting an external probe. Pressure and Linux observations run
without Panel thresholds, storage, or an observation service.
The common subscription parser is exercised through the Host parse port on
supplied bytes, without a fetcher, Panel publishing or any optional component.

The default build omits the Observability Extra implementation; verification checks the
actual test package graph. With `with_observability_extra`, lifecycle fixtures call
the same Host `componenthost.Registry` and `Supervisor` as Panel with
the actual pinned Observability Extra `Start`/`Stop` and Host managed-job drain.
A finite registration adapter dispatches jobs only when a test explicitly asks.
Cases cover ABSENT, INSTALLED_DISABLED, ENABLED_UNSUPPORTED,
ENABLED_UNHEALTHY, ENABLED_HEALTHY and UNKNOWN. Readiness is assessed from
the fixture's actual sampling result; successful Start alone does not create
Health evidence. Tests retain incomplete drains for retry, release registrations
after successful drain and prove stopped jobs cannot resume owned work.
No import starts a service, and ordinary disable does not remove owned data or
external enforcement effects. Panel persistence, authentication and privileged
network execution remain outside this harness.

The pin verifiers reject mutable versions, local replacement/workspace/overlay substitution, checksum drift, changed derived fixtures and duplicate editable implementations. Only the reviewed provider replacement paths in the two build roots are allowed. Intentional accepted pin updates can refresh derived fixtures using each verifier's `--sync-fixtures` option.

## Licensing

Contracts and Host retain their original GPLv3 license and source attribution. This repository's original conformance harness retains its existing licensing status. Module consumption does not publish a Node or Solovey UI product release.
