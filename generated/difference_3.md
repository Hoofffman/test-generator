# Logical Differences: Current Project vs Example

## 1. `LegacyId` source — Different data source

| File | Current (test-generator) | Example |
|------|-------------------------|---------|
| `assembler.go` | `LegacyId: entity.Id` (from message body) | `LegacyId: key.Id` (from Kafka header key) |

These should be the same value in practice, but the example uses the canonical source (the message key header), while the current project uses the entity body field.


## 3. Inverted indexes — Current does MORE than example

The current project creates and wires 4 inverted indexes (hospital, address_physical, address_postal, title) with FK extraction functions in `keys.go`. The example has zero active indexes — `indexRelations()` processes an empty `entries` slice.

This isn't a missing feature — the current project is ahead of the example here.

## 4. `ExcludedSites` when flag is empty — Different behavior

**Current** (`main.go:122-125`):
```go
var excludedSites []string
if *excludeSites != "" {
    excludedSites = strings.Split(*excludeSites, ",")
}
```
Result: `nil` when empty.

**Example** (`main.go:132`):
```go
ExcludedSites: strings.Split(*excludeSites, ","),
```
Result: `[""]` (slice with one empty string) when empty.

The current version is more correct — the example could theoretically match records with empty site UIDs.

## 5. `NumericActiveToStatus` default return — Slightly different

**Current** (`status.go:12`): `return 0, fmt.Errorf(...)`
**Example** (`active.go:12`): `return Status_STATUS_UNSPECIFIED, fmt.Errorf(...)`

Functionally identical (`STATUS_UNSPECIFIED = 0`), but the example is more explicit.

## 6. Missing debug logging

The example has debug logs in 3 places that the current project doesn't:
- **Consumer**: `meta.Logger.Debug("consumed contact", ...)` after `store.Get()`
- **Assembler**: `meta.Logger.Debug("Assembling contact", ...)` at start
- **Producer**: `meta.Logger.Debug("publishing result model", ...)` after assembly

## 8. Missing OTel shutdown error logging

**Example** logs errors when OTel shuts down:
```go
if err := otelShutdown(context.Background()); err != nil {
    slog.Error("[main] failed to shutdown OpenTelemetry", "error", err)
}
```
**Current** silently discards the error.

## 9. Missing healthcheck startup log

The example logs `slog.Info("[main] Starting healthcheck server on :8080/healthcheck")`. The current project doesn't.

## 10. Missing error wrapping context

The example wraps errors with descriptive context (e.g., `fmt.Errorf("unable to index relation: %v", err)`). The current project returns bare errors throughout consumer/producer/runner.


