# Documentation Index

`membership` owns organizations, membership, Discord-style roles,
hierarchy, permissions, and invitations for JiffyCRM.

| Document | Source of truth for |
| --- | --- |
| [AGENTS.md](../AGENTS.md) | Hard constraints, invariants, agent rules, implementation status |
| [Architecture](architecture.md) | Components, request flows, bootstrap, caching, design decisions |
| [API reference](api.md) | RPCs, messages, validation, status codes, examples |
| [Data model](data-model.md) | Tables, constraints, indexes, transactions, migrations |
| [Security](security.md) | Threat model, PII handling, hierarchy, invitation tokens |
| [Operations](operations.md) | Configuration, provisioning, deployment, health, troubleshooting |
| [Development](development.md) | Local setup, tests, proto generation, migrations, conventions |
| [Versioning](versioning.md) | Version file, semantic policy, bump procedure |

Authoritative sources:

- Wire contract: `api/proto/membership/v1/membership.proto`
- Schema: `migrations/*.up.sql`
- Permission codes: `internal/permission/codes.go` and the seed migration
- Agent rules: `AGENTS.md`

If documentation and code disagree, treat this list as the order of precedence
and fix the documentation as part of the change.
