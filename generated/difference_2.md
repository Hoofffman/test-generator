# Logical Differences: test-generator vs ezyvet-flow-animal-owner (example)

## Identical (no logical difference)

- **Proto files** (both `store.proto` and `out.proto`) - byte-for-byte identical
- **`internal/pb/store/active.go`** - identical
- **`pb/out` status helper** (`NumericActiveToStatus`) - same logic
- **Assembler** - same transform logic, same empty assemblers array, same `formatDateOfBirth`
- **Producer** - same assemble → marshal → reduce → sink flow
- **Consumer** - same `toKeyAndValue`, `filter` (inverted boolean convention but same outcome), `emit`

## Current project has done MORE than the example

1. **4 FK inverted indexes** + namespaces + `keys.go` - the example has none (empty `indexRelations`, empty `keys.go`, only 2 namespaces vs 6)
2. **All 10 entity topic flags/config** vs example's single `contact_topic`
3. **Better tombstone guard** - current checks `!found || persisted.Uid == ""` before sending tombstone; example always calls `producer.Tombstone(persisted.Uid)` which would tombstone with an empty key if the contact was never stored
4. **`ConsumerProducer` interface** - better for testability vs example's concrete `Producer` type

## Logical differences where the current project diverges from the example

### 1. Missing DataDog `app` tag

- **Example** (`cmd/main.go:231`): `tags := []string{fmt.Sprintf("app:%s", appName)}`
- **Current** (`cmd/main.go:267`): passes `nil` for tags

### 2. Flag defaults missing or zeroed

| Flag                   | Example default              | Current default |
|------------------------|------------------------------|-----------------|
| `backup_interval`      | `5 * time.Minute`            | `0`             |
| `runner_batch_workers` | `1`                          | `0`             |
| `s3_sync_timeout`      | `2 * time.Minute`            | `0`             |
| `dd_interval`          | `5 * time.Second`            | `0`             |
| `dd_service`           | `appName` ("ezyvet-animal-owner") | `""`       |
| `healthcheck_port`     | `"8080"`                     | `""`            |

These could cause runtime issues if the flags aren't explicitly set (e.g., `s3_sync_timeout=0` means instant timeout, `healthcheck_port=""` means invalid listen address).

### 3. OTel shutdown context

- **Example** (`cmd/main.go:253`): uses `context.Background()` for OTel shutdown - more robust since it won't be cancelled
- **Current** (`cmd/main.go:283`): uses the passed `ctx` which may already be cancelled during shutdown

### 4. `createOutputTopic` uses SourceOptions instead of ProducerOptions

- **Example**: `createOutputTopic(ctx, cfg, cfg.ProducerOptions...)`
- **Current**: `createOutputTopic(topicCtx, cfg.Brokers, cfg.Topics.Sink, cfg.SourceOptions)`

Both contain auth, so functionally equivalent, but semantically the example's choice of `ProducerOptions` is more appropriate for topic creation.

## Summary

The current project covers all the example's logic and has additional FK indexing infrastructure. The gaps are limited to flag defaults, a missing DataDog tag, and two minor context/options choices in `main.go`. The flag defaults (#2) are the most impactful - they could cause real issues at runtime.
