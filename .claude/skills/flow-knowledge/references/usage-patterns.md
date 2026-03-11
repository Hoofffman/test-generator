# Flow Library Usage Examples

## Table of Contents
- [Inverted Index Usage](#inverted-index-usage)
- [Testing Utilities (flowtest)](#testing-utilities-flowtest)

---

## Inverted Index Usage

Inverted indexes track parent→child relationships. When a parent entity changes, scan the index to find all affected children.

### Indexing (during Consume)

```go
// Track that this animal belongs to a species.
// Index handles cleanup: removes old parent→child, adds new parent→child.
// If persistedParent equals receivedParent, it's a no-op.
err := speciesIndex.Index(persistedSpeciesKey, receivedSpeciesKey, animalKey)
```

### Scanning (during Emit)

```go
// When species changes, find all animals referencing it.
err := speciesIndex.Scan(speciesKey, func(animalKeyBytes []byte) error {
    animalKey := &ezyvetpb.Key{}
    if err := proto.Unmarshal(animalKeyBytes, animalKey); err != nil {
        return err
    }
    return producer.Produce(animalKey, meta)
})
```

### Direct Delete

```go
// Remove a specific parent→child relationship
err := speciesIndex.Delete(speciesKey, animalKey)
```

### Invalidation

```go
// Remove ALL children under a parent (e.g., entity deleted)
err := speciesIndex.InvalidatePrefix(speciesKey)
```

### Existence Check

```go
// Check if parent has at least one child
exists, err := speciesIndex.Exists(speciesKey)
```

---

## Testing Utilities (flowtest)

The `flowtest` package provides test helpers for flow-based applications.

### Integration Tests

Tests use an embedded Kafka broker on `localhost:9092`:

```go
func TestIntegration(t *testing.T) {
    flowtest.InitLogging(t)

    brokers := []string{"localhost:9092"}
    topics := []string{"test-species", "test-animal", "test-output"}

    flowtest.CreateTopics(t, brokers, topics, 5*time.Second)
    t.Cleanup(func() {
        flowtest.DeleteTopics(t, brokers, topics, 5*time.Second)
    })

    // Produce test data
    producer := flowtest.Producer(t, brokers, 0)
    producer.ProduceSync(ctx, &kgo.Record{
        Topic:   "test-species",
        Key:     marshalKey(speciesKey),
        Value:   marshalProto(species),
        Headers: ezyvetHeaders(speciesKey),
    })

    // Create and run the full pipeline
    runner, err := NewRunner(ctx, testConfig(t))
    require.NoError(t, err)

    require.NoError(t, runner.Run(ctx))

    // Verify output topic
    consumer := flowtest.Consumer(t, brokers, "test-output", 0, 0)
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()
    results := flowtest.ConsumeRecords(ctx, t, consumer, 1, func(r *kgo.Record) *pb.EnrichedAnimal {
        msg := &pb.EnrichedAnimal{}
        proto.Unmarshal(r.Value, msg)
        return msg
    })
    assert.Len(t, results, 1)
}
```

### Test Configuration

```go
func testConfig(t *testing.T) Config {
    return Config{
        RunnerConfig: flowtest.RunnerConfig(),      // Small batches, no exhaust
        SinkConfig:   flowtest.BufferedSinkConfig(), // Small buffers
        SourceOpts:   flowtest.SourceOptions(),      // Low fetch min
        DBOpts:       flowtest.DBOptions(),          // WithCache:2MB, WithMemTable:4MB/2
        DBDir:        t.TempDir(),
        BackupDir:    t.TempDir(),
    }
}
```

### Unit Tests — Mock Producer

```go
type mockProducer struct {
    records []*kgo.Record
    mu      sync.Mutex
}

func (m *mockProducer) ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults {
    m.mu.Lock()
    defer m.mu.Unlock()
    m.records = append(m.records, rs...)
    return kgo.ProduceResults{}
}

func (m *mockProducer) Flush(ctx context.Context) error { return nil }
func (m *mockProducer) Close() {}
```
