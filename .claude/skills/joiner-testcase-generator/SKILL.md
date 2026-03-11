---
name: joiner-testcase-generator
description: Generate comprehensive test cases for a Kafka stream joiner from a requirements/design document. Use when the user provides a joiner requirements file and wants test cases generated, or asks to "generate test cases", "write test scenarios", or "create test coverage" for a stream joiner. Input is a requirements .md file describing entities, relationships, propagation chains, output field mappings, filtering rules, and tombstone behavior. Output is a structured .md file with a reviewer summary at the top followed by detailed test cases covering all real-world scenarios.
---

# Joiner Testcase Generator

## Global Context

**Default paths** (used unless the user specifies otherwise):

| Purpose | Default |
|---------|---------|
| **Input file** | `./generated/.agent/requirements.md` (output from the requirements-analysis skill) |
| **Output directory** | `./generated/.agent` |
| **Output filename** | `{service-name}-testcase.md` (derived from the Service Name in the requirements document) |

The skill reads the requirements document from the input path and writes the test case document to the output directory.

## Overview

Analyze a joiner requirements document and produce a comprehensive test case document. The output has two parts:
1. **Summary section** (front) — a reviewer-facing overview with a coverage table and trigger × outcome matrix
2. **Detailed test cases** — grouped by category, covering every scenario that can occur in production

## Step 1: Analyze the Requirements Document

Read the requirements file. If the user has not specified an input file, use `./generated/.agent/requirements.md` (see Global Context). Extract:

### Entity Classification
Classify every entity into one of these roles:
- **Root entity**: The assembled output entity (e.g., Animal). Changes always emit an output.
- **Leaf entity**: No upstream parents in the joiner graph (e.g., Species, Breed, Hospital, Demeanour). Changes propagate to root.
- **Middle entity**: Has a parent leaf and is a parent of root (e.g., Contact). Changes propagate through to root.
- **Junction entity**: Implements a many-to-many relationship between root and a leaf (e.g., AnimalDemeanour).

### Key Extractions
From the requirements document, extract:

- **Propagation chains**: Each path from leaf → root (including multi-hop and junction-based)
- **Output field mapping**: Which fields from which entities appear in output — these are "relevant fields"
- **Reducer fields**: Per entity, which fields trigger re-assembly when changed
- **Filtering rules**: Which entities have `active` flag filtering and the behavior (exclude from assembly vs. delete)
- **Tombstone behavior**: For each entity, whether tombstone "keeps" (triggers output) or "filters" (no output, clean indexes)
- **Inverted indexes**: Which indexes exist — these reveal what fan-outs are possible
- **Nullable FKs**: Which FK fields on root/middle entities can be null
- **FK dependency entities**: Which parent entities are required by the assembler — when a non-null FK references one of these entities, the assembler requires the referenced record to exist in the store before it will emit

### Determining "Relevant" vs "Irrelevant" Fields

A field is **relevant** (triggers re-assembly when changed) if ANY of these are true:
1. It appears in the **Output Field Mapping** (directly mapped to an output field)
2. It appears in the **Filtering Rules** as a field that controls assembly inclusion (e.g., `active` flag on Demeanour or junction entities) — because changing it alters the assembled output
3. It is a **FK field** used for lookups or propagation

A field is **irrelevant** only if it is NOT in the reducer fields list for that entity. The requirement document only includes fields that are relevant to the joiner in the input schema; any field not listed in the reducer fields section is not present in the reducer's view. If only such unlisted fields change in the source database, the reducer receives an identical message and produces 0 outputs.

**CRITICAL:** The `active` flag on entities with filtering rules (e.g., Demeanour, junction entities) is a **relevant field** — it controls whether the record is included in assembly. When `active` changes (e.g., 1→0 or 0→1), the assembled output changes, so the reducer detects a difference and emits. Do NOT classify `active` as irrelevant on entities that have filtering rules.

### OutputReducer Deduplication (Hash-Based Suppression)

After the assembler produces an output, the **OutputReducer** compares the hash of the new assembled output against the hash of the **previously published output** for that root entity. If the hashes match (i.e., the output is identical), the OutputReducer **suppresses publishing** and produces **0 messages**.

**Why this matters for test expectations:**
An event may trigger the assembler to run and produce a valid output, but if the assembled output is identical to the last published output, the OutputReducer suppresses it. The test must expect **0 messages**, not 1.

**Common scenarios where OutputReducer suppresses output:**
1. **Junction arrives before its leaf entity (out-of-order):** The root was previously emitted (e.g., `demeanour[] = []`). A junction record arrives referencing a leaf that hasn't arrived yet. The assembler runs, but the missing leaf is excluded from assembly. The output is still `demeanour[] = []` — identical to the previous emission. OutputReducer suppresses → **0 messages**.
2. **Leaf entity arrives with `active=0` when junction already existed:** If the root was previously emitted without this leaf (e.g., `demeanour[] = []` because the leaf hadn't arrived), and the leaf now arrives with `active=0`, the assembled output is still `demeanour[] = []`. OutputReducer suppresses → **0 messages**.
3. **Junction insert with `active=0`:** The root was previously emitted with some `demeanour[]`. The new junction record is inactive, so it's excluded from assembly. If no other changes occurred, the assembled output is identical. OutputReducer suppresses → **0 messages**.
4. **Any event that triggers re-assembly but produces identical output** — for instance, a leaf entity update where the leaf is not currently referenced by any junction's active records.

**Key principle:** To determine the expected message count, always ask: *"Will the assembled output after this event be DIFFERENT from the last published output for this root entity?"* If yes → 1 message. If no (identical hash) → 0 messages.

### FK Dependency Gate (Assembler Readiness)

When the root entity (or a middle entity) has a **non-null FK** pointing to a parent/dependency entity, the assembler checks whether that referenced entity exists in the store. If the referenced entity has **not yet arrived**, the assembler returns `ready=false` and **emission is suppressed** (0 messages). This is the "FK dependency gate."

**Key distinction — null FK vs non-null FK to missing entity:**
- **FK = null**: The entity has no reference to that parent. The assembler treats this as valid — the output simply has empty/default values for that parent's fields. Emission proceeds normally.
- **FK = non-null but referenced entity not in store**: The entity claims a parent exists but the parent hasn't arrived yet. The assembler is not ready. Emission is suppressed (0 messages). When the parent later arrives, the assembler becomes ready and emission occurs.

**This affects test expectations in two main scenarios:**
1. **Null/Missing FK tests (stale FK)**: When a root entity is created with a non-null FK pointing to a parent that hasn't arrived, expect **0 messages** (not 1 message with empty parent fields).
2. **Out-of-order tests**: When the root entity arrives before its FK dependency, expect **0 messages** from the root event. The later-arriving dependency triggers **1 message** (the first and only emission for that root).

**Important**: This gate applies per-entity based on the assembler implementation. Not all FK relationships are gated — only those where the assembler explicitly checks for the dependency's existence. Analyze the requirements to determine which parent entities are assembly dependencies. Typically, entities whose fields are required for the output assembly (e.g., Hospital providing `primary_hospital` and `source.sap_id`) are gated, while optional collection entities (e.g., EmailPhone, junction entities) are not gated because their absence simply means an empty collection.

## Step 2: Build the Test Category Plan

Use the category taxonomy in `references/test-categories.md` to enumerate the test cases needed. Adapt categories to the specific entities in this joiner:

1. **Root entity direct changes** — insert, update by field type (core, boolean, date, computed)
2. **Per leaf entity** — insert (no refs), insert (late/with pre-existing refs), update relevant field, update irrelevant field
3. **Per middle entity** — same as leaf, plus FK-to-parent change
4. **Per junction entity** — insert (add association), delete (remove), update (root FK change → 2 outputs), update (leaf FK change), update (no FK change → 0 outputs), active flag variants
5. **FK update scenarios** — each nullable FK on root changed to different valid parent; multiple FKs simultaneously; FK→null; null→FK; middle entity FK to leaf changed
6. **Cascading propagation** — multi-hop chains; large fan-out scenarios
7. **Null/missing FK** — each nullable FK null on insert (0 or 1 output depending on gate); stale FK with non-null FK to missing dependency (0 output due to FK dependency gate)
8. **Delete/tombstone** — one test per entity based on tombstone behavior from requirements
9. **Out-of-order** — each dependency arriving after the entity that references it (FK dependency gate: root emits 0 messages until gated dependency arrives; the dependency's arrival triggers the first emission); junction arriving before its leaf entity (OutputReducer deduplication: if root already emitted, assembled output is unchanged → 0 messages); complete reverse-order chain
10. **Multiple entity relationships** — fan-out: N roots share same parent; multi-level fan-out
11. **Many-to-many** — 0, 1, many associations; add/remove cycle
12. **Complex real-world** — business narratives combining multiple change types (adoption, merger, data correction, lifecycle, concurrent updates, collection swap)
13. **Irrelevant field updates** — per entity, fields NOT in output changed → 0 outputs; mixed relevant+irrelevant → relevant wins
14. **Active flag filtering** — if applicable per requirements (active=0 on insert, active 1→0, active 0→1, mixed active/inactive on same root)

## Step 3: Write the Output Document

Write the output to the output directory. If the user has not specified an output path, use `./generated/.agent/{service-name}-testcase.md` where `{service-name}` is the Service Name from the requirements document (see Global Context).

### Structure

Follow the format in `assets/testcase-template.md`. The document structure is:

```
# {ServiceName} Test Cases
(brief description)

---

## Summary
### Coverage Overview (table: category → count)
### Trigger × Outcome Matrix (table: entity × operation → expected outputs)
### Propagation Chain Summary (text/diagram)

---

## Table of Contents

---

## 1. {RootEntity} Direct Changes
## 2. {LeafEntity1} Changes
...
## N. Irrelevant Field Update Scenarios
## N+1. Active Flag Filtering Scenarios

---

## Summary (repeat at bottom)
```

### Per Test Case Format

Each test case uses this structure:

```markdown
### X.Y {Descriptive Title}

**Scenario:** One sentence describing what happens.

**Preconditions:**
- State of existing data before the triggering event

**Input:** Which entity, which CDC event type (insert/update/delete), what changed

**Expected Output:**
- Number of messages generated in sink topic
- What each output message contains (key field values)
- For 0-message cases, explain why (no refs, irrelevant field, active=0, tombstone filtered)

---
```

### Summary Table Guidelines

The **Coverage Overview** table at the top lists each category and its test case count.

The **Trigger × Outcome Matrix** is a compact table showing:
- Rows: each entity type (root, each leaf, each middle, each junction)
- Columns: Insert → outputs | Update (relevant) → outputs | Update (irrelevant) → outputs | Delete/Tombstone → outputs
- Cell values: expected number of sink messages (use "N" for variable fan-out, "0" for no output, "1 (tombstone)" for tombstone pass-through)

The **Propagation Chain Summary** shows the propagation paths as text arrows or a short list, e.g.:
```
Hospital → Contact → Animal
Species → Animal
Demeanour → AnimalDemeanour → Animal
```

## Step 4: Quality Checklist

Before finalizing, verify:

- [ ] Every entity in the requirements has at least one test case
- [ ] Every propagation chain has a cascading test
- [ ] Every nullable FK has a null-value test
- [ ] Every entity's tombstone behavior is tested
- [ ] Out-of-order scenarios cover every dependency edge
- [ ] Irrelevant field update tests exist for every entity type
- [ ] Active flag filtering tests exist for every entity with `active` flag filtering
- [ ] `active` flag is NEVER classified as irrelevant for entities with filtering rules — verify no contradiction between irrelevant-field tests and active-flag tests
- [ ] Stale FK tests (non-null FK to missing dependency) expect 0 outputs, NOT 1 with empty fields — FK dependency gate suppresses emission
- [ ] Out-of-order tests where root arrives before a gated FK dependency expect 0 outputs from the root event; the dependency's arrival triggers the first emission
- [ ] No test case uses id=0 or FK=0 — all IDs start from 1
- [ ] Junction leaf-FK-change tests produce 1 output (not 2); only root-FK-change produces 2 outputs
- [ ] OutputReducer deduplication is accounted for — when a junction arrives before its leaf entity (out-of-order), and the root was already emitted with an empty collection, expect 0 messages (not 1) because the assembled output is identical to the previous emission
- [ ] Active=0 leaf arrival when root was already emitted without that leaf expects 0 messages (OutputReducer dedup: output unchanged)
- [ ] Summary table counts match actual test case counts
- [ ] Summary is at the top of the document

## Key Rules

- **OutputReducer deduplication = 0 outputs when assembled output unchanged** — even when an event triggers the assembler, if the assembled output is hash-identical to the previously published output for that root entity, the OutputReducer suppresses publishing. Always compare the new assembled state against the last published state to determine expected message count.
- **Never generate output for leaf/middle tombstones if requirements say "Filter out"** — these tombstones clean up local indexes only
- **Junction tombstones that "Keep"** trigger re-emission of the root entity with updated collection
- **Active=0 ≠ delete** — active=0 means excluded from assembly; the record still exists in store. Events with active=0 still process normally (store update, propagation, re-emission). The filtering only happens at assembly time when building the sink message.
- **Active flag IS a relevant field** — on entities with filtering rules (e.g., Demeanour, junction entities), `active` changes the assembled output. When `active` changes from 1→0 or 0→1, outputs MUST be emitted. Never classify `active` as "irrelevant" for entities with filtering rules.
- **Irrelevant field change = 0 outputs** — only fields in the reducer fields list trigger re-assembly. The requirement document only lists relevant fields in the input schema. If a field is not in the reducer fields list, changes to it produce an identical CDC message from the reducer's perspective.
- **Fan-out is explicit** — use concrete numbers (e.g., "3 messages") when preconditions state exact counts; use "N" when variable
- **Never use id=0 in test cases** — in CDC, entity IDs always start from 1. Using id=0 can cause panics in the implementation. Do not generate test cases with FK=0 or id=0 as test data. Use null/unset to represent missing FK references instead.
- **Multiple outputs from one input** — junction reassignment (root FK changed) produces 2 outputs (old root loses, new root gains). Junction leaf FK change produces only 1 output (current root re-emitted with updated collection).
- **Collection swap produces 2 outputs, not 4** — when two root entities swap a junction association by updating the leaf FK (not root FK), each junction update produces 1 output for its current root entity. Total = 2 messages across the 2 updates. The 2-output-per-update rule only applies when the ROOT FK changes (reassignment to different root).
- **FK dependency gate — non-null FK to missing entity = 0 outputs** — when a root or middle entity has a non-null FK referencing a parent entity that has not yet arrived in the store, the assembler returns `ready=false` and suppresses emission. This is different from FK=null, where the assembler treats it as "no reference" and emits with empty/default parent fields. The missing dependency's later arrival triggers the first emission. This rule affects stale FK tests (expect 0 messages, not 1 with empty fields) and out-of-order tests (root arriving before its FK dependency emits 0 messages; the dependency's arrival emits 1 message).
