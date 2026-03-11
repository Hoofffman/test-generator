# Logical Differences: Current Project vs Example (ezyvet-flow-animal-owner)

## High Severity

### 1. Store not cleaned on tombstone (consumer.go)

**Current project** (lines 82-87): On tombstone, skips `store.Persist` — the old contact record stays in the store:

```go
if val == nil {
    if found { return c.producer.Tombstone(persisted.Uid, meta) }
    return nil
}
// Persist only happens below (non-tombstone path)
```

**Example** (lines 54-59): Calls `store.Persist(key, nil)` before tombstoning — this deletes the record from the store:

```go
c.store.Persist(key, val) // val is nil → clears the record
if val == nil { return c.producer.Tombstone(persisted.Uid, meta) }
```

**Impact**: In the current project, a deleted contact remains in the store. If a sub-entity later triggers re-assembly, the stale contact would still be found and emitted.

---

### 2. Producer uses `record.SetPartitioningKey` (producer.go)

**Current project** (lines 54-59, 79-84): Uses `record.SetPartitioningKey()` on all output records.

**Example** (lines 51, 84): Creates plain `&kgo.Record{Key: b, ...}` without `SetPartitioningKey`.

**Impact**: This affects how records are routed to Kafka partitions in the output topic. With `SetPartitioningKey`, the partitioner uses a separate field for partition assignment vs the record key.

---

### 3. Partitioner: Murmur2 vs Static (main.go)

**Current**: `partitioner.NewMurmur2()` — hash-based partitioning.
**Example**: `partitioner.NewStatic(cfg.Partition)` — always sends to the same partition.

**Impact**: Fundamentally different output partitioning strategy.

---

## Medium Severity

### 4. Partition discovery: direct flag vs K8s worker name (main.go)

**Current**: `flag.Int("partition", 0, ...)` — direct partition number.
**Example**: `flow.ExtractPartitionNumber(*workerName)` — extracted from K8s pod name.

**Impact**: The example's approach is standard for the ezyvet-flow deployment pattern on K8s.

---

### 5. StatusFromActive: error handling (assembler.go + pb/out)

**Current**: `StatusFromActive(active)` — never returns error, treats any non-1 value as INACTIVE.
**Example**: `NumericActiveToStatus(active)` — returns error for values other than 0 or 1, which causes `assembleOwner` to return nil (assembly aborted).

**Impact**: Current project silently swallows bad data; example treats it as an error.

---

### 6. CreatedAt: nil-safe vs always set (assembler.go)

**Current**: `EpochToTimestamp(contact.CreatedAt)` returns nil if 0.
**Example**: `timestamppb.New(time.Unix(contact.CreatedAt, 0))` — always returns a timestamp (epoch 0 = 1970-01-01).

**Impact**: Different output for contacts with no `created_at` value.

---

## Low Severity

### 7. EpochToDate: zero vs negative check (assembler.go / convert.go)

**Current**: `EpochToDate(epoch)` returns nil only for `epoch == 0`.
**Example**: `formatDateOfBirth(timestamp)` returns nil for `timestamp <= 0`.

**Impact**: Negative timestamps would produce a valid date in the current project but nil in the example.

---

### 8. Missing OTel resource attributes (otel.go)

**Current**: No OTel resource attributes (no service name, no partition).
**Example**: Sets `ServiceName` and `partition` attribute on the OTel resource.

**Impact**: Metrics lack identifying context in monitoring dashboards.

---

### 9. Fewer DB tuning options (main.go)

**Current**: Only configures cache size.
**Example**: Configures cache, memtable size/count, and compactors.

---

### 10. Missing `internal/pb/store/active.go`

**Example** has `IsActive(value uint32) (bool, error)` utility. Current project doesn't have it. This will be needed by sub-entity consumers for active flag filtering.

---

### 11. Missing test file

**Example** has `pb/out/animalowner_test.go`. Current project has none.

---

## Notes

- **Consumer headers**: Current uses `meta.Headers`, example uses `record.Headers`. The current approach (`meta.Headers`) is the correct modern pattern for the flow framework.
- **Tombstone guard on `found`**: Current correctly checks `if found` before tombstoning. Example ignores the `found` boolean, which could tombstone with an empty UID. Current is better here.

---

## Summary Table

| # | Difference | Severity | File |
|---|-----------|----------|------|
| 1 | Store not cleaned on tombstone | **High** | consumer.go |
| 2 | SetPartitioningKey used | **High** | producer.go |
| 3 | Murmur2 vs Static partitioner | **High** | main.go |
| 4 | Direct partition flag vs K8s extraction | **Medium** | main.go |
| 5 | StatusFromActive swallows errors | **Medium** | assembler.go, pb/out |
| 6 | CreatedAt nil for 0 vs always set | **Medium** | assembler.go |
| 7 | EpochToDate 0 vs <=0 check | **Low** | convert.go |
| 8 | Missing OTel resource attributes | **Low** | otel.go |
| 9 | Fewer DB tuning options | **Low** | main.go |
| 10 | Missing IsActive utility | **Low** | internal/pb/store |
| 11 | Missing test file | **Low** | pb/out |
