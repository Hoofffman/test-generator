# Test Case Category Taxonomy

> **Global Rule:** Never use `id=0` or `FK=0` in test case data. In CDC, entity IDs always start from 1. Using id=0 can cause panics in the implementation. Use null/unset to represent missing FK references instead.

> **Global Rule — OutputReducer Deduplication:** After the assembler produces an output, the OutputReducer compares the hash of the new output against the previously published output for that root entity. If the hashes match (output is unchanged), publishing is suppressed → **0 messages**. When determining expected message counts, always ask: *"Will the assembled output after this event be DIFFERENT from the last published output?"* This commonly affects: (1) junction arriving before its leaf entity (root already emitted with empty collection → still empty → 0 messages), (2) leaf arriving with `active=0` when root was already emitted without it (output unchanged → 0 messages), (3) any re-assembly that produces identical output to the previous emission.

## Table of Contents
1. [Root Entity Direct Changes](#1-root-entity-direct-changes)
2. [Leaf Entity Changes (Simple FK)](#2-leaf-entity-changes-simple-fk)
3. [Middle Entity Changes (Indirect FK)](#3-middle-entity-changes-indirect-fk)
4. [Junction Table Changes (Many-to-Many)](#4-junction-table-changes-many-to-many)
5. [Foreign Key Update Scenarios](#5-foreign-key-update-scenarios)
6. [Cascading Propagation Scenarios](#6-cascading-propagation-scenarios)
7. [Null / Missing FK Scenarios](#7-null--missing-fk-scenarios)
8. [Delete / Tombstone Scenarios](#8-delete--tombstone-scenarios)
9. [Out-of-Order Message Scenarios](#9-out-of-order-message-scenarios)
10. [Multiple Entity Relationship Scenarios](#10-multiple-entity-relationship-scenarios)
11. [Many-to-Many Relationship Scenarios](#11-many-to-many-relationship-scenarios)
12. [Complex Real-World Scenarios](#12-complex-real-world-scenarios)
13. [Irrelevant Field Update Scenarios](#13-irrelevant-field-update-scenarios)
14. [Active Flag Filtering Scenarios](#14-active-flag-filtering-scenarios)

---

## 1. Root Entity Direct Changes

Generate one test per key change type for the root entity:

- **Insert (New Record)**: Brand-new root entity with all FK references populated
- **Update – Core Fields**: Change a scalar field (name, code, microchip, notes, etc.)
- **Update – Boolean Flags**: Toggle boolean status fields (active, dead, desexed, etc.)
- **Update – Date Fields**: Change a date field (date_of_birth, date_of_death, etc.)
- **Update – Computed/Derived Fields**: Change inputs that feed a computed output (e.g., insurance_number + insurance_supplier → insured)

---

## 2. Leaf Entity Changes (Simple FK)

For each **leaf entity** (entities with no upstream parents, e.g. Species, Breed, Hospital, Demeanour):

- **Insert – No existing references**: 0 output messages; entity stored for future lookups
- **Insert – With pre-existing references (late arrival)**: Output messages for all root entities that already reference this leaf
- **Update – Relevant field changed**: Output messages for all root entities referencing this leaf
- **Update – Irrelevant field changed**: 0 output messages (reducer filters no-op changes)

---

## 3. Middle Entity Changes (Indirect FK)

For each **middle entity** (entities that are children of a leaf and parents of the root, e.g. Contact):

- **Insert – No existing references**: 0 output messages
- **Insert – With pre-existing root references (late arrival)**: Output messages for affected root entities
- **Update – Relevant field changed**: Output messages for affected root entities
- **Update – FK to parent changed (re-assignment)**: Root entities gain new parent's data
- **Update – Irrelevant field changed**: 0 output messages

---

## 4. Junction Table Changes (Many-to-Many)

For each **junction entity** (e.g. AnimalDemeanour linking root ↔ leaf):

- **Insert – Adds new association to root entity**: 1 output for the root entity
- **Insert – First association for root entity**: Root entity output gains non-empty collection
- **Delete – Removes one association**: Root entity output collection shrinks by one
- **Delete – Last association removed**: Root entity output collection becomes empty
- **Update – Root FK changed (reassignment)**: 2 outputs (old root loses, new root gains)
- **Update – Leaf FK changed**: 1 output for root entity with updated collection entry
- **Update – No FK change (id-only)**: 0 output (irrelevant field update)
- **Active flag: active=0 on insert**: 0 output (excluded from assembly; OutputReducer dedup: assembled output unchanged)
- **Active flag: active 1→0**: Output message with record excluded from collection
- **Active flag: active 0→1**: Output message with record now included in collection

> **Note:** Do NOT generate test cases with FK=0 or id=0. In CDC, IDs always start from 1. Using id=0 can cause panics in the implementation.

---

## 5. Foreign Key Update Scenarios

Test every FK field on the root entity being changed:

- For each FK on root → parent entity: Change FK to a different valid parent
- Multiple FKs changed simultaneously in a single update
- FK changed to null (orphaning)
- FK changed from null to valid (adoption)

Also test FK changes on middle entities:

- Middle entity FK to leaf changed (e.g., Contact hospital_id changed)

---

## 6. Cascading Propagation Scenarios

Test multi-hop propagation chains:

- **Two-hop**: Leaf → Middle → Root (e.g., Hospital → Contact → Animal)
- **Three-hop via junction**: Leaf → Junction → Root (e.g., Demeanour → AnimalDemeanour → Animal)
- **Large fan-out**: Leaf with many descendants (1+ contacts × N+ animals) all get updated
- **Mixed depths**: Root entity simultaneously affected by updates at multiple chain depths

---

## 7. Null / Missing FK Scenarios

For each nullable FK on the root entity:

- Root created with FK = null (no parent data in output; assembler treats null FK as valid — emits with empty/default parent fields)
- Root created with FK pointing to non-existent parent (parent not yet arrived) — **FK dependency gate: 0 outputs** because the assembler returns `ready=false` when the non-null FK references a dependency that is not in the store. Emission occurs later when the dependency arrives.
- Root FK set to null (owner removed / orphaned)
- Root with all FKs null (minimal record)

For middle entities:

- Middle entity created with FK = null (no grandparent; partial data in output)

> **CRITICAL — null FK vs stale FK distinction:**
> - **FK = null**: No reference to parent. Assembler is ready. Output has empty/default parent fields. **Emit normally.**
> - **FK = non-null, parent not in store**: Reference to parent that hasn't arrived. Assembler is NOT ready. **0 outputs.** The parent's later arrival triggers emission.

---

## 8. Delete / Tombstone Scenarios

One test per entity type, based on tombstone behavior from requirements:

- **Root entity tombstone**: Tombstone emitted to sink; root removed from indexes
- **Junction entity tombstone** (if kept): Re-emit affected root entities with updated collection
- **Leaf entity tombstone** (if filtered): 0 output; only clean up local indexes — referencing roots get stale data on next re-assembly
- **Middle entity tombstone** (if filtered): Same as leaf — 0 output; referencing roots get stale data

Key distinction to test: the difference between "filter out" entities (no back-propagation on delete) vs. "keep" entities (tombstone triggers output).

---

## 9. Out-of-Order Message Scenarios

Test each dependency arriving later than expected:

- Root arrives before any of its parents (leaf / middle entities)
- Middle entity arrives before its parent (leaf entity)
- Junction record arrives before its root entity
- Junction record arrives before its leaf entity
- Complete reverse-order chain: everything arrives bottom-up
- Late-arriving leaf after multiple root updates

**FK dependency gate applies here:** When the root entity arrives before a gated FK dependency (non-null FK to a parent not yet in store), the root event produces **0 outputs** (assembler not ready). The dependency's later arrival triggers **1 output** (the first emission for that root). This is different from null FK, where the root would emit immediately with empty parent fields.

**OutputReducer deduplication applies here:** When a junction record arrives before its leaf entity (e.g., AnimalDemeanour arrives before Demeanour), the assembler runs but the missing leaf is excluded from assembly. If the root entity was already emitted with an empty collection (e.g., `demeanour[] = []`), the new assembled output is identical → OutputReducer suppresses publishing → **0 messages**. The leaf's later arrival triggers the actual change and produces **1 message**.

Expected outputs at each step depend on what data is available, whether all FK dependencies are satisfied, AND whether the assembled output differs from the last published output (OutputReducer deduplication).

---

## 10. Multiple Entity Relationship Scenarios

Test fan-out: one parent change affecting many root entities:

- Multiple root entities with same leaf parent: leaf update → N outputs
- Multiple root entities with same middle parent: middle update → N outputs
- Multiple middle entities with same leaf parent, each with N roots: leaf update → sum of all roots outputs
- Multiple junction records sharing same leaf entity: leaf update → N distinct root outputs

---

## 11. Many-to-Many Relationship Scenarios

Specifically for junction-based collections on the root entity:

- Root with 0 associations in collection
- Root with 1 association
- Root with multiple associations
- Add second/subsequent association
- Remove one of multiple associations (collection shrinks but not empty)
- Leaf entity used by exactly 1 root (targeted update)
- Same leaf entity added then removed (add/remove cycle)

---

## 12. Complex Real-World Scenarios

Business-narrative scenarios that combine multiple change types:

- **Ownership transfer**: Root FK changed to different middle entity in different grandparent
- **Bulk migration**: Many middle entities transferred to new leaf parent in one operation
- **Data correction**: Leaf or middle entity data corrected affecting many roots
- **Lifecycle**: Root created → relationships established → multiple updates → final delete (tombstone)
- **Concurrent updates**: Root and its parents updated near-simultaneously (N outputs expected)
- **Collection swap**: Two roots swap a junction leaf FK (requires 2 junction updates; each update emits 1 output for its current root → 2 total outputs). Note: 2-output-per-update only applies when the ROOT FK changes, not the leaf FK.
- **Bulk assignment**: New leaf created and immediately assigned to many roots via junction

---

## 13. Irrelevant Field Update Scenarios

For each entity type, test updates where only fields NOT in the reducer fields list change:

- Leaf entity: only irrelevant field changes → 0 outputs
- Middle entity: only irrelevant field changes → 0 outputs
- Root entity: fields not in reducer fields list → 0 outputs
- Junction entity: only fields not in reducer fields list change (excluding active and FK fields) → 0 outputs
- Mixed update: irrelevant + relevant field change together → outputs triggered by relevant change only
- Repeated irrelevant updates: multiple consecutive irrelevant updates → 0 outputs each time

Per-entity, identify which fields are in the **Reducer Fields** section of the requirements. Only fields NOT listed there are irrelevant.

> **CRITICAL:** The `active` flag on entities with filtering rules (Demeanour, junction entities) is a **relevant field** — it controls assembly inclusion and changes the output. NEVER classify `active` as irrelevant for filtered entities. When `active` changes, outputs ARE emitted. Test `active` changes in the "Active Flag Filtering" category (section 14), not in this section.
>
> The requirement document only includes relevant fields in the input schema. Fields not in the schema are not visible to the reducer — if only such fields change in the source DB, the reducer receives an identical message and produces 0 outputs.

---

## 14. Active Flag Filtering Scenarios

If any entity has an `active` flag that affects assembly (from "Filtering Rules" in requirements):

- **Leaf entity insert with active=0**: Event processes normally (store, propagation), but at assembly time the record is excluded from the output collection. However, **OutputReducer deduplication applies**: if the root entity was already emitted and the assembled output (with the inactive leaf excluded) is identical to the previous emission, the OutputReducer suppresses publishing → **0 messages**. Outputs are only emitted if the assembled output actually changes (e.g., the leaf was previously absent and now its arrival changes the assembly in some other way).
- **Leaf entity update active 1→0**: Outputs emitted for affected root entities. The record is now excluded from assembly, so the output collection shrinks.
- **Leaf entity update active 0→1**: Outputs emitted for affected root entities. The record is now included in assembly, so the output collection grows.
- **Junction entity insert with active=0**: Junction record stored but excluded from assembly. 0 outputs (the root entity's collection is unchanged because the inactive record is filtered at assembly time).
- **Junction entity update active 1→0**: 1 output for root entity. Collection excludes this record.
- **Junction entity update active 0→1**: 1 output for root entity. Collection now includes this record.
- Mixed: root entity has some active=1 and some active=0 associations — output contains only active ones
- Both leaf and junction inactive: if both the leaf entity (e.g., Demeanour) and the junction entity (e.g., AnimalDemeanour) have active flags, BOTH must be active=1 for the record to appear in the output collection.

> **IMPORTANT:** active=0 does NOT mean "delete". The event is processed normally through the pipeline. The `active` flag only controls filtering at assembly time when building the sink message. active=0 records are stored and indexed — they just don't appear in the assembled output.
