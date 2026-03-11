---
name: root-entity-writer
description: Generate the project skeleton and root entity implementation for a Kafka stream joiner Go project following the ezyvet-flow architecture. Takes a requirements doc (file path or inline content) as input and generates the full project structure including root entity consumer/assembler/producer, runner wiring, config, main.go, proto files, and go.mod. Use when the user wants to generate, scaffold, or create the root entity of a stream joiner, or when a requirements.md is provided and the user asks to generate the root entity code or project skeleton.
---

# Root Entity Writer

Generate a stream joiner project skeleton with root entity implementation from a requirements document.

## Scope — ROOT ENTITY ONLY

**This skill generates ONLY the root entity and project skeleton. Do NOT generate code for sub-entities.**

What this means concretely:
- **Assembler**: Only the root entity store field. Map only root entity fields to output. For output fields that come from sub-entities, leave `// TODO(sub-entity): added by sub-entity skill` placeholders. Do NOT create sub-assembler methods, do NOT add sub-entity stores or indexes to the Assembler struct.
- **Runner**: Create only the root entity store, reducer, and root entity consumer. All inverted indexes, sub-entity stores, sub-entity sources, and sub-entity consumers are `// TODO(sub-entity)`.
- **Namespace**: Define only the root entity store namespace and Reducer. All inverted index namespaces are `// TODO(sub-entity)` — they are added by sub-entity skills.
- **Consumer**: Root entity consumer only — this is already scoped correctly by the pattern.
- **Store proto**: ALL entity messages (shared proto file — this is the one exception).
- **Config Topics**: ALL entity topic fields (needed even if consumers come later — this is the other exception).
- **Output proto**: Full output message structure (defines the contract).

Even though the requirements doc and schema files describe all entities, **ignore sub-entity information** when generating Go code (except for store.proto, out.proto, and config Topics).

## Output Location

**All generated files MUST be written directly to the current working directory (project root).** For example, `cmd/main.go` goes to `./cmd/main.go`, NOT to `./generated/cmd/main.go` or any other subdirectory.

## Prerequisites

**Do NOT invoke `/flow-knowledge` upfront.** This skill uses a two-pass approach:
- **Pass 1**: Generate project skeleton using only this skill's reference files
- **Pass 2**: Invoke `/flow-knowledge` once, then fill in flow library TODOs

**Do NOT read or browse external repositories or local library source code (e.g., the flow library source at `/Users/*/go/src/...`).**

## Input

Required:
- **Requirements doc**: File path or inline content of `requirements.md`

Optional (but recommended for accurate proto generation):
- **Input topic schemas**: One or more files describing input entity schemas (JSON, proto, or DDL).
- **Output topic schema**: File describing the output/sink message schema.

When schema files are provided, use them as the **primary source** for `store.proto` and `out.proto`.

## Workflow

### Step 1: Parse Requirements

Read the requirements doc and extract:
- **Service name** (from `## Service` → `Name`)
- **Root entity** name and output message name (from `## Root Entity`)
- **All entities** and their relationships (from `## Entity Relationships`)
- **Store proto fields** for each entity (from `## Output Field Mapping` source fields + FK fields)
- **Output proto structure** (from `## Output Field Mapping`)
- **Inverted indexes** (from `## Inverted Indexes`)
- **Filtering rules** (from `## Filtering Rules`)
- **Tombstone behavior** (from `## Tombstone Behavior`)
- **Active flag handling** (from `## Active Flag Handling`)
- **Data quality limits** (from `## Additional Requirements`)

### Step 2: Derive Naming

See [references/project-structure.md](references/project-structure.md) for full naming conventions.

- Go module: `github.com/idexx-laboratories/ezyvet-flow-{service-name-without-joiner-suffix}`
- App constant: `ezyvet-{service-name-without-joiner-suffix}`
- Root entity package: lowercase root entity name (e.g., `Contact` → `contact`)

### Step 3: Generate Proto Files and Compile

**3a. Generate proto files:**

1. **`internal/pb/store/store.proto`** — ALL entity messages (not just root)
2. **`pb/out/out.proto`** — output message with enums and sub-messages

See [references/code-patterns.md](references/code-patterns.md) → Proto Patterns.

**3b. Compile with protoc:**

```bash
protoc --go_out=. --go_opt=paths=source_relative <path/to/file.proto>
```

If missing external imports (`google/type/*.proto`), download to `./proto/` and retry with `--proto_path=./proto`.

### Step 4: Generate Enum and Utility Helper Files

For each enum mapping in requirements (numeric→enum, string→enum), generate a Go helper:

- **Output enums** → `pb/out/{enum_name}.go` (e.g., `NumericActiveToStatus`)
- **Store enums** → `internal/pb/store/{enum_name}.go`

Always generate **`internal/pb/store/active.go`** with the `IsActive` utility:

```go
func IsActive(value uint32) (bool, error) {
    switch value {
    case 0: return false, nil
    case 1: return true, nil
    default: return false, fmt.Errorf("invalid active value: %d (must be 0 or 1)", value)
    }
}
```

This is needed by sub-entity consumers for active flag filtering.

### Step 5: Generate Project Skeleton (Pass 1)

Generate all Go files using [references/code-patterns.md](references/code-patterns.md). For files that need flow library APIs, write the struct/function skeleton and mark the body with `// TODO(flow): implement in Pass 2`.

**Generation order:**

1. **`.gitignore`**
2. **`go.mod`** — direct dependencies only
3. **`internal/ns/ns.go`** — namespace constants
4. **`config/config.go`** — Topics + App structs
5. **`internal/{root-entity}/keys.go`** — empty file (FK helper functions are added by sub-entity skills)
6. **`internal/{root-entity}/assembler.go`** — root entity field mapping only; sub-entity fields are `TODO(sub-entity)` placeholders
7. **`internal/{root-entity}/producer.go`** — struct + method signatures with `TODO(flow)` bodies
8. **`internal/{root-entity}/consumer.go`** — struct + helper signatures with `TODO(flow)` body for Consume
9. **`internal/runner.go`** — function signature with `TODO(flow)` body; only root entity components
10. **`cmd/otel.go`** — OTel boilerplate
11. **`cmd/main.go`** — flags + config construction (fully implemented), `run()` with `TODO(flow)` body. **S3 mount function must be fully implemented** (see s3-sync section in code-patterns.md).

**What to fully implement in Pass 1:**
- Proto files + compilation + enum helpers
- Config structs, namespace constants (root entity store + Reducer only), go.mod, .gitignore
- keys.go — empty package file (FK helpers added by sub-entity skills)
- Assembler — root entity fields only; sub-entity output fields get `// TODO(sub-entity)` placeholders
- Main flags and config construction
- S3 mount (`awaitMount`) — uses s3-sync library, NOT flow
- OTel boilerplate

**What to leave as `TODO(flow)` in Pass 1:**
- `Consumer.Consume()` body
- `Producer.Produce()`, `Tombstone()`, `publish()` bodies
- `runner.NewRunner()` body (all flow wiring)
- `cmd/main.go` `run()` body (flow component creation)

### Step 6: Fill in Flow Implementation (Pass 2)

Now invoke `/flow-knowledge` to get the flow library API details. Then fill in all `TODO(flow)` markers:

**Runner** (`internal/runner.go`):
- `backup.Restore` → shared database + offset map
- Create root entity store only (all inverted indexes, sub-entity stores/sources are `// TODO(sub-entity)`)
- Create root entity source only (sub-entity sources are `// TODO(sub-entity)`)
- Create reducer, wire assembler → producer → consumer (root entity only)
- `flow.NewConsumerGroup` with root entity consumer only + `flow.NewRunner`

**Consumer** (`consumer.go`):
- Implement `Consume`: parse → filter → get persisted → index → persist (ALWAYS, even tombstone) → tombstone/produce
- Implement `indexRelations`, `emit`, `toKeyAndValue`

**Producer** (`producer.go`):
- `Produce`: assembler.Assemble → publish
- `Tombstone`: reducer.Invalidate → kafka.Sink with nil value
- `publish`: proto.Marshal → reducer.Published → kafka.Sink

**Main run()** (`cmd/main.go`):
- createOutputTopic, setupDataDog, setupOTel, `partitioner.NewStatic(cfg.Partition)`, source client, kafka producer, buffered sink, archiver, middleware, runner, healthcheck

### Step 7: Self-Review

Check:
- `.pb.go` files exist next to each `.proto` file
- All imports reference the correct module path
- No `TODO(flow)` markers remain
- Enum helpers cover all mappings from requirements
- Assembler handles root entity output fields only; sub-entity fields have `TODO(sub-entity)` placeholders
- No sub-entity stores, indexes, or consumers exist (only `TODO(sub-entity)` comments)
- s3-sync uses sub-packages (`s3-sync/s3` and `s3-sync/sync`), NOT root package

### Step 8: Compilation Verification

**Mandatory. Code generation is NOT complete until the project compiles.**

**8a. Run `go mod tidy`:**

If it fails with "module found but does not contain package" → check for wrong s3-sync root import.

**8b. Run `go build ./...`:**

If it fails, fix errors and re-run. If you cannot resolve an error, re-check `/flow-knowledge` for the correct API.

**8c. Iterate until clean build.**

## Important Notes

- **See "Scope — ROOT ENTITY ONLY" section at the top for the authoritative scoping rules.**
- Store proto includes ALL entities (shared proto file) — this is intentional.
- Config Topics includes ALL entity topics (needed even if consumers come later) — this is intentional.
- Output proto includes the full output message structure — this is intentional.
- Everything else (assembler, runner, ns, consumer, keys) is root entity only.
