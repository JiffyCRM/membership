# Versioning

## Source of truth

The release version lives in one file:

```text
VERSION
```

Current version: `0.1.0`.

Builds inject it into the binary:

```bash
make version
make build
./bin/membership --version
```

The server logs the version at startup.

## Semantic versioning

`MAJOR.MINOR.PATCH`, starting at `0.1.0` while the service is pre-1.0.

| Change | Bump |
| --- | --- |
| New RPC or backward-compatible field | MINOR |
| Behavior change that existing callers may notice | MINOR (pre-1.0) or MAJOR |
| Breaking proto change (field removal/renumbering, type change, RPC removal) | MAJOR |
| Bug fix with no contract change | PATCH |
| Documentation, tests, internal refactor | PATCH |

Pre-1.0, breaking changes are allowed but must still be documented and paired
with a coordinated caller update.

## Compatibility rules

- Never renumber or reuse proto field numbers.
- Reserve removed field numbers and names.
- Additive fields are safe within a major version.
- The vendored identity-link proto may only change when identity-link changes
  its contract; keep the wire package `identity.v1` stable.
- Database migrations must be forward-only in production. The `down` file is
  for development and recovery, not for rolling back a live tenant database.

## Bump procedure

1. Decide the bump type.
2. Edit `VERSION`.
3. Update the README if the release changes setup or behavior.
4. Run:

```bash
make test
make build
./bin/membership --version
```

5. Build and tag the image:

```bash
make docker-build
docker tag membership:<version> jiffycrm/membership:<version>
```

6. Record notable API/schema changes in the release notes or PR description.

## Image tags

- `jiffycrm/membership:<version>` — immutable release
- `jiffycrm/membership:latest` — optional convenience pointer

Deployments should pin an immutable version.
