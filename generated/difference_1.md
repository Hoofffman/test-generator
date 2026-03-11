# Logical Differences: Current (test-generator) vs Example (ezyvet-flow-animal-owner)


## 2. Consumer: `toKeyAndValue` — Header Source

**Current**: `ezyvet.KeyFromHeaders(meta.Headers)`
**Example**: `ezyvet.KeyFromHeaders(record.Headers)`

The current project reads keys from `meta.Headers`, the example reads from `record.Headers`. Should be record.header

## 4. Consumer: Index Pattern

**Example** uses a generic, extensible pattern:

```go
type indexEntry struct {
    index store.ProtoInvertedIndex
    fk    func(*ezyvetpb.Key, *storepb.Contact) *ezyvetpb.Key
}
var entries []indexEntry  // empty now, sub-entities add entries
for _, e := range entries { e.index.Index(...) }
```

**Current** uses direct, hardcoded index calls. Both achieve the same result currently, but the example's pattern is more extensible for adding sub-entities.

---

## 5. Assembler: Sub-assembler Pattern

**Example** uses a generic assembler chain with timestamp tracking:

```go
type assembler struct {
    name string
    fn   func(*outpb.AnimalOwner, *ezyvetpb.Key, *storepb.Contact, flow.Meta) (bool, int64, error)
}
var assemblers []assembler
for _, a := range assemblers {
    ok, updatedAt, err := a.fn(out, key, &contact, meta)
    if !ok { return nil, false, nil }  // skip if assembler says not ready
    latestUpdatedAt = max(latestUpdatedAt, updatedAt)
}
out.ModifiedAt = timestamppb.New(time.Unix(max(latestUpdatedAt, contact.UpdatedAt), 0))
```

**Current** uses TODO stubs and sets `ModifiedAt` only from `contact.UpdatedAt`. Both produce the same output currently, but the example has the infrastructure for sub-assembler readiness gating and cross-entity timestamp tracking.

---

## 6. main.go: Default Config Values

| Setting | Current | Example |
|---------|---------|---------|
| `backup_max_checkpoints` | **3** | **24** |
| `backup_tiered_arch_interval` | **24h** | **1h** |
| `runner_max_batches` | **100** | **20** |
| `rate_logger_interval` | **10s** | **1min** |
| `healthcheck_lag` | **5min** | **1min** |
| `log_level` | string `"INFO"` | int `0` |
| `db_root_dir` | `"/data"` | `""` |
| `broker` flag name | `broker` | `brokers` |
| `BufferedSinkCfg` | **zero value** | **`sink.DefaultBufferedConfig()`** |
| `RunnerCfg` | **literal struct** | **`flow.DefaultRunnerConfig()` + overrides** |

The example uses `flow.DefaultRunnerConfig()` and `sink.DefaultBufferedConfig()` which likely contain important defaults the current project misses by using zero values.

---

## 7. main.go: TieredDir Path

**Example**: `filepath.Join(*backupTieredDir, strconv.Itoa(partition))` — appends partition number
**Current**: `*backupTieredDir` — uses the raw path without partition isolation

This means multiple partitions on the same node would **collide on the same tiered backup directory** in the current project.

---

## 8. main.go: Context & Resource Cleanup

**Example does, current does NOT**:
- `ctx, cancel := context.WithCancel(ctx)` + `defer cancel()` in `run()`
- `defer sourceClient.Close()` and `defer producer.Close()`
- 10-second timeout on `createOutputTopic`

---

## 9. main.go: DataDog Setup

**Example** adds `kgo.SeedBrokers(brokers...)` to the source monitor kafka opts. **Current** doesn't — the source monitor may not be able to connect to Kafka.

---

## 10. main.go: Healthcheck Server

**Example**: Registers at explicit `/healthcheck` path with read/write timeouts:

```go
mux.Handle("/healthcheck", hc)
server := &http.Server{Addr: ..., Handler: mux, ReadTimeout: 1*time.Second, WriteTimeout: 1*time.Second}
```

**Current**: Passes handler directly as `http.Server.Handler` (responds on all paths, no timeouts).

---

## 11. main.go: Error Handling in `consumeErrorsFor`

**Example**: Panics on error (recoverable by goroutine recovery)
**Current**: `log.Fatalf` (immediately kills process)

---

## 12. main.go: ExcludedSites Empty Handling

**Example**: `strings.Split(*excludeSites, ",")` always — when flag is empty, produces `[""]`
**Current**: Checks `*excludeSites != ""` first — produces `nil` when empty

The example could pass `[""]` as an excluded site, which might incorrectly filter records.

---

## Summary

### Things the current project does that the example doesn't (extra work, not differences to fix):
- Pre-built inverted indexes and FK helpers for 4 relationships
- All sub-entity topic configs and flags
- Safer tombstone guards

### Things the example does that the current project is missing or diverges on:
1. **`emit` method** for sub-entity propagation (missing)
2. **Generic assembler/index patterns** for extensibility (different approach)
3. **`DefaultRunnerConfig()` / `DefaultBufferedConfig()`** instead of zero values
4. **TieredDir with partition suffix** (critical for multi-partition deployments)
5. **SeedBrokers in DataDog source monitor**
6. **Context cancellation and resource cleanup** (`defer Close()`)
7. **Healthcheck routing and timeouts**
8. **`toKeyAndValue` using `record.Headers` vs `meta.Headers`**

The most impactful logical gaps are **#3** (default configs), **#4** (tiered dir partition isolation), **#5** (DataDog connectivity), and **#6** (resource cleanup).
