# {ServiceName} Test Cases

Comprehensive test cases for the {RootEntity} stream joiner based on the requirements defined in the requirements document.

> **Note:** All entity IDs in test data start from 1. id=0 is never used as it can cause panics in the implementation.

---

## Summary

### Coverage Overview

| Category | Test Cases |
|----------|------------|
| {RootEntity} Direct Changes | N |
| {LeafEntity1} Changes | N |
| {LeafEntity2} Changes | N |
| {MiddleEntity} Changes | N |
| {JunctionEntity} Junction Changes | N |
| Foreign Key Update Scenarios | N |
| Cascading Propagation Scenarios | N |
| Null/Missing FK Scenarios | N |
| Delete/Tombstone Scenarios | N |
| Out-of-Order Message Scenarios | N |
| Multiple Entity Relationship Scenarios | N |
| Many-to-Many Relationship Scenarios | N |
| Complex Real-World Scenarios | N |
| Irrelevant Field Update Scenarios | N |
| Active Flag Filtering Scenarios | N |
| **Total** | **N** |

### Trigger × Outcome Matrix

> One row per triggering event source; columns show the expected sink output count.

| Trigger Source | Insert → outputs | Update (relevant) → outputs | Update (irrelevant) → outputs | Delete/Tombstone → outputs |
|----------------|-----------------|----------------------------|-------------------------------|---------------------------|
| {RootEntity} | 1 | 1 | 0 or 1 | 1 (tombstone) |
| {LeafEntity1} | 0 (no refs) / N | N | 0 | 0 |
| {LeafEntity2} | 0 (no refs) / N | N | 0 | 0 |
| {MiddleEntity} | 0 (no refs) / N | N | 0 | 0 |
| {JunctionEntity} | 1 | 1 or 2 | 0 | 1 |

### Propagation Chain Summary

```
{LeafEntity} → {MiddleEntity} → {RootEntity}
{LeafEntity} → {RootEntity}
{LeafEntity} → {JunctionEntity} → {RootEntity}
```

---

## Table of Contents

1. [{RootEntity} Direct Changes](#{section-anchor})
2. [{LeafEntity1} Changes](#{section-anchor})
3. [{MiddleEntity} Changes](#{section-anchor})
4. [{JunctionEntity} Junction Changes](#{section-anchor})
5. [Foreign Key Update Scenarios](#{section-anchor})
6. [Cascading Propagation Scenarios](#{section-anchor})
7. [Null/Missing Foreign Key Scenarios](#{section-anchor})
8. [Delete/Tombstone Scenarios](#{section-anchor})
9. [Out-of-Order Message Scenarios](#{section-anchor})
10. [Multiple Entity Relationship Scenarios](#{section-anchor})
11. [Many-to-Many Relationship Scenarios](#{section-anchor})
12. [Complex Real-World Scenarios](#{section-anchor})
13. [Irrelevant Field Update Scenarios](#irrelevant-field-update-scenarios)
14. [Active Flag Filtering Scenarios](#active-flag-filtering-scenarios)

---

## 1. {RootEntity} Direct Changes

### 1.1 {RootEntity} Insert (New Record, All Dependencies Present)

**Scenario:** A brand new {rootEntity} is inserted into the database with all FK-referenced parent entities already in the store.

**Preconditions:**
- {ParentEntity} records already exist in the system
- No {JunctionEntity} records exist for this {rootEntity}
- All non-null FK dependencies are satisfied (referenced entities exist in store)

**Input:** {RootEntity} CDC insert event with all FK references populated

**Expected Output:**
- 1 message generated in sink topic
- Output contains core {rootEntity} data ({list key fields})
- Output contains {parentField} from referenced {ParentEntity}
- Output contains empty {collection}[] array

---

### 1.2 {RootEntity} Update – Core Fields

**Scenario:** An existing {rootEntity}'s core fields are updated.

**Preconditions:**
- {RootEntity} record exists with all relationships established

**Input:** {RootEntity} CDC update event with modified core fields

**Expected Output:**
- 1 message generated in sink topic
- Output reflects the new field values
- All relationship data remains unchanged

---

### 1.N {RootEntity} Update – Boolean/Date/Computed Fields

*(Repeat pattern for each distinct field category in the root entity)*

---

## 2. {LeafEntity} Changes

### 2.1 {LeafEntity} Insert (No Existing References)

**Scenario:** A new {leafEntity} is added with no {rootEntity} references yet.

**Preconditions:**
- No {rootEntity} records reference this {leafEntity}

**Input:** {LeafEntity} CDC insert event

**Expected Output:**
- 0 messages generated in sink topic
- {LeafEntity} stored for future lookups

---

### 2.2 {LeafEntity} Update – Relevant Field Changed

**Scenario:** A {leafEntity}'s output-relevant field is updated.

**Preconditions:**
- {LeafEntity} exists
- N {rootEntity} records reference this {leafEntity}

**Input:** {LeafEntity} CDC update event with changed {relevantField}

**Expected Output:**
- N messages generated in sink topic
- All outputs have updated {outputField} value

---

*(Continue with late-arrival and irrelevant-field patterns)*

---

## N. Irrelevant Field Update Scenarios

> **Note:** When only fields NOT in the reducer fields list are updated, NO output message should be generated. The `active` flag on entities with filtering rules is a RELEVANT field — do not test it here. Test active flag changes in the Active Flag Filtering section instead.

### N.1 {Entity} Update – Non-output Field Changed

**Scenario:** {Entity}'s {irrelevantField} is updated (not used in output).

**Preconditions:**
- {Entity} exists
- N {rootEntity} records in downstream chain

**Input:** {Entity} CDC update event (only {irrelevantField} changed)

**Expected Output:**
- **0 messages generated in sink topic**
- No {rootEntity} outputs because no output-relevant field changed

---

## N+1. Active Flag Filtering Scenarios

> **Note:** {JunctionEntity} and {LeafEntity} have an `active` field. When `active=0`, records are excluded from assembly but NOT treated as deletes. The `active` flag is a RELEVANT field — changes to it trigger re-assembly and emit outputs.

### N+1.1 {LeafEntity} Insert with active = 0

**Scenario:** A {leafEntity} is inserted with active=0. The event processes normally (stored, propagated), but at assembly time the record is excluded from the output collection.

**Preconditions:**
- N {JunctionEntity} records (active=1) reference this {leafEntity}; N {rootEntity} records affected

**Input:** {LeafEntity} CDC insert event with active = 0

**Expected Output:**
- **N messages generated in sink topic**
- {RootEntity} outputs re-assembled; this {leafEntity} excluded from {collection}[] (active=0 filtering at assembly time)

---

### N+1.2 {LeafEntity} Update active 1→0

**Scenario:** {LeafEntity} active changed from 1 to 0. Outputs emitted with record excluded from assembly.

**Preconditions:**
- {LeafEntity} exists (active=1); N {JunctionEntity} records (active=1) link to it; N {rootEntity} records affected

**Input:** {LeafEntity} CDC update event with active=0

**Expected Output:**
- **N messages generated in sink topic**
- All outputs have {collection}[] excluding this {leafEntity}

---

### N+1.3 {LeafEntity} Update active 0→1

**Scenario:** {LeafEntity} active changed from 0 to 1. Outputs emitted with record now included in assembly.

**Preconditions:**
- {LeafEntity} exists (active=0); N {JunctionEntity} records (active=1) reference it

**Input:** {LeafEntity} CDC update event with active=1

**Expected Output:**
- **N messages generated in sink topic**
- All outputs now include this {leafEntity} in {collection}[]

---

### N+1.4 {JunctionEntity} Insert with active = 0

**Scenario:** A {junctionEntity} record is inserted but marked as inactive.

**Preconditions:**
- {RootEntity} exists with {collection}[] = [{existing}]
- {LeafEntity} exists and is active

**Input:** {JunctionEntity} CDC insert event with active = 0

**Expected Output:**
- **0 messages generated in sink topic**
- Inactive junction record does not trigger {rootEntity} output
- {RootEntity}'s {collection}[] remains [{existing}]

---

## Summary

This test suite covers:

| Category | Test Cases |
|----------|------------|
| {RootEntity} Direct Changes | N |
| ... | ... |
| **Total** | **N** |

These test cases ensure comprehensive coverage of:
- All input topics
- All entity relationships (FKs and junction tables)
- All change propagation paths
- Edge cases (nulls, deletions, out-of-order)
- Real-world business scenarios
- Duplicate message prevention (irrelevant field updates)
- Active/inactive record filtering
