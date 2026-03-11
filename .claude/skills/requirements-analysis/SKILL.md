---
name: requirements-analysis
description: Analyze input topic and output sink topic schemas to generate a comprehensive requirements.md for a Kafka stream joiner. Use when the user wants to analyze schemas for a stream joiner, generate joiner requirements, or understand data flow between Kafka topics. Accepts any schema format (JSON, JSON Schema, YAML, proto, or inline definitions) describing input topic entities and the output sink topic message.
---

# Stream Joiner Requirements Analyzer

## Global Context

**Default paths** (used unless the user specifies otherwise):

| Purpose | Default |
|---------|---------|
| **Input directory** (schema files) | `./generated/.agent` |
| **Output directory** | `./generated/.agent` |
| **Output filename** | `requirements.md` |

**Accepted input formats**: JSON, JSON Schema, YAML, Protobuf (`.proto`), or inline text pasted by the user. The user may provide:
- **Two files** — one describing input topic entities, one describing the output sink topic message
- **A single file** — containing both input and output schema definitions
- **Inline content** — pasted directly in the chat

The skill acquires and understands the schemas, then writes `requirements.md` to the output directory. Follow the three phases below in strict order.

## Schema Roles

The agent must identify two categories of schema from whatever the user provides:

| Role | Description |
|------|-------------|
| **Input topics' schema** (store) | Defines the entities consumed from Kafka input topics and stored in the joiner's local store. Typically contains multiple flat entity definitions with foreign-key relationships between them. |
| **Output sink topic's schema** (out) | Defines the single message emitted to the output/sink Kafka topic. Typically a single nested/hierarchical structure that assembles fields from multiple input entities. |

These roles are determined during Phase 1 through format heuristics and user confirmation — never assumed silently.

## Known Field Conventions — Never Ask About These

- Any field named `site_id` or `site_uid` in the **output** schema comes from the **Kafka message header of the root entity's input topic**. There is always a `site_uid` in the topic header. Do not ask the user where this field comes from; record it as: _Source: Root entity topic header / `site_uid`_.

---

## Phase 1: Input Acquisition

Acquire, parse, classify, and confirm the user's schema definitions before any analysis begins. This phase has four steps that must be followed in order.

### Step 1 — Locate Input Files

1. Check if the user has already provided file paths or pasted schema content inline. If so, skip to Step 2.
2. Check the default input directory (`./generated/.agent/`) for schema files — any files with extensions `.json`, `.yaml`, `.yml`, `.proto`, or `.schema`.
3. If schema files are found in the default directory, inform the user what was found and proceed to Step 2.
4. If **no files are found and the user has not provided input**, proceed to Step 1b.

### Step 1b — Ask the User for Input

Do NOT silently browse the project. Ask the user directly:

> I couldn't find schema files in `./generated/.agent/`. Please provide the schema definitions for your input topics and output sink topic. You can provide them as:
>
> - **Separate files** — one for input entities, one for output (provide file paths or paste content)
> - **A single file** containing both input and output schemas
> - **Any format**: JSON, JSON Schema, YAML, Protobuf, or pasted inline
>
> What are the input topic entity schemas and the output sink topic schema for your joiner?

If the user responds with something like "just find it" or "check the project," THEN browse the project for candidate schema files:
- Search common locations: `schemas/`, `proto/`, `api/`, `contracts/`, and the project root
- Look for files with extensions: `.json`, `.yaml`, `.yml`, `.proto`, `.schema`
- Present all candidates in a list and ask the user to confirm which ones to use

**Do not proceed until the user has provided or confirmed at least one schema source.**

### Step 2 — Parse and Classify Schemas

Read the provided file(s) or inline content. Determine:

**2a — Format detection**

Identify the format of each input: JSON Schema, raw JSON example, Protobuf, YAML, or free-form text. No specific format is required — work with whatever is provided.

**2b — Role classification**

Determine which schema(s) describe **input topic entities** (store) and which describe the **output sink topic** (out). Apply these heuristics in order:

1. **Filename hints** — If the file name contains "store", "input", "source", or "entity", classify as input topics. If it contains "out", "output", or "sink", classify as output sink.
2. **Explicit structure** — If a single file has separate top-level keys like `"input"` / `"output"`, `"store"` / `"sink"`, or similar, split by those keys.
3. **Shape analysis** — Multiple flat entity definitions with foreign-key fields between them (`*_id` fields referencing other entities) are likely input topic schemas. A single nested/hierarchical structure assembling fields from multiple sources is likely the output sink schema.
4. **If uncertain** — Ask the user to clarify which parts are input vs. output. Do not guess silently.

**2c — Entity extraction**

From the input topic schemas, extract:
- All entity/message names
- All fields per entity with their types
- Candidate foreign keys (fields ending in `_id` or referencing other entity names)

From the output sink topic schema, extract:
- The root output message (the top-level structure emitted to the sink topic)
- All nested sub-messages and repeated/array fields
- All leaf fields with their types

### Step 3 — Present Understanding and Verify

Present a structured summary to the user for confirmation:

```
## My Understanding of Your Schemas

### Input Topic Entities (Store)
| Entity | Fields |
|--------|--------|
| EntityA | field1 (type), field2 (type), ... |
| EntityB | field1 (type), field2 (type), ... |

### Output Sink Topic
| Message | Fields |
|---------|--------|
| OutputMsg | field1 (type), field2 (type), nested_msg { ... } |

### Classification Reasoning
- [Brief explanation of why each schema was classified as input vs. output]

Please confirm this is correct, or tell me what needs to change.
```

The user may:
- **Confirm** → proceed to Step 4
- **Correct classification** — swap input/output roles, add or remove entities
- **Correct field details** — fix types, rename fields, add missing fields

**Repeat Step 3 after every correction until the user explicitly confirms.**

### Step 4 — Lock and Proceed

Once the user confirms, treat the parsed and confirmed schemas as the canonical input for the rest of this skill. Proceed to Phase 2.

---

## Phase 2: Analyze & Ask

Using the confirmed schemas from Phase 1, deduce as much as possible, then ask the user only for information that cannot be determined from the schema — specifically **domain/architecture decisions**, not deployment or infrastructure details.

### 2a — What to Deduce from the Schemas

From the **input topic schemas** (store):
- All entity names
- All fields per entity and their types
- Candidate foreign keys: integer fields whose name ends in `_id`, matches another entity name (lowercased), or clearly references another entity (e.g., `animal`, `contact`, `hospital_id`)
- Entities that have an `active` field (integer/boolean) — these likely have active-flag semantics

From the **output sink topic schema** (out):
- The root output message (the top-level structure that will be emitted to the sink topic)
- All nested sub-messages and repeated/array fields
- Candidate field-to-source mappings based on matching names (e.g., `name` → entity `.name`, `first_name` → Contact.first_name)
- Fields that are clearly hardcoded or computed (enums, booleans derived from numeric fields, timestamps converted from unix integers)
- Any `site_id`/`site_uid` output field → always from root entity topic header (do NOT ask)

### 2b — What to Ask the User

Only ask about **domain and architecture** — things that cannot be determined from the schemas. Do NOT ask about deployment details, infrastructure config, Go module paths, topic name patterns, or GUID flag names.

Group your questions clearly. Ask all of them in a single message so the user can answer at once. State your deductions and ask the user to confirm or correct.

**Group 1: Root entity**
- Which entity in the input schemas is the **root entity** — the one whose lifecycle (create/update/delete) drives output to the sink topic? Other entities propagate changes through the root entity.
- _Tip: present your best guess (e.g., the entity that most output fields come from) and ask for confirmation._

**Group 2: Entity relationships**
- Present your deduced FK candidates as a table. Ask the user to confirm, correct, or add missing relationships.
- For each relationship confirm cardinality (1:1, 1:N, N:N) and whether it is a junction/bridge table.
- Example: _"I detected these candidate FKs — please confirm or correct: Animal.client_contact → Contact (1:N), Animal.breed → Breed (1:N), ..."_

**Group 3: Output field mapping (ambiguous fields only)**
- For each output field you **cannot** confidently map, ask explicitly.
- For obvious name matches, state your assumption and only ask the user to flag corrections.
- For computed/transformed fields (timestamps, booleans from integers, enums), describe your best-guess transform and ask for confirmation.
- Example: _"I assume `insured` = `insurance_number != "" || insurance_supplier != 0` — correct?"_
- Do NOT ask about `site_id`/`site_uid` (see Known Field Conventions above).

**Group 4: Behavior & rules**
- **Filtering**: Are any entities filtered at ingest (e.g., dropped when active=0 on arrival)?
- **Tombstone behavior**: For non-root entities, should tombstones trigger re-emission of related root entities, or only clean up local indexes?
- **Active flag**: For entities with an `active` field, does active=0 mean "exclude from assembly" (treat as if deleted)?
- **Reducer fields**: For each entity, which fields are "relevant" — an update that only changes other fields should NOT trigger a new sink message?

**Group 5: Extra requirements**
- _"Are there any additional requirements not covered above (e.g., custom transforms, special error handling, population of inactive data, data enrichment)?"_

### 2c — Iterate Until Confirmed

After the user responds, synthesize their answers. Ask follow-up questions only if an answer is ambiguous or contradictory. Once you have a complete picture, proceed to Phase 3.

---

## Phase 3: Generate requirements.md

Generate a `requirements.md` file in the output directory. By default, write to `./generated/.agent/requirements.md` (see Global Context). Use the structure below exactly. Populate every section based on Phase 2 findings.

### Required Sections

```markdown
# Joiner Requirements

## Service

- **Name**: `<service-name>`
- **Description**: <description>

---

## Root Entity

- **Entity**: `<RootEntityName>`

---

## Entity Relationships

| Parent Entity | Child Entity | Relationship | FK Field in Child | Notes |
|---|---|---|---|---|
| ... | ... | 1:N | field_name | ... |

---

## Propagation Chain

Describe how changes cascade from each entity to the root entity.

    <EntityA> → <EntityB> → [ROOT] (explanation)
    <ROOT> → [ROOT] (direct change)

---

## Output Field Mapping

| Output Field | Source Entity | Source Field | Transform |
|---|---|---|---|
| ... | ... | ... | direct copy / hardcoded / formula |

> **Convention**: Any `site_id` or `site_uid` output field is sourced from the root entity's Kafka topic header (`site_uid`), not from any store entity field.

---

## Filtering Rules

- **<Entity>**: <rule or "none">

---

## Tombstone Behavior

- **Default**: propagate all events
- **<Entity>**: <override if any>

---

## Active Flag Handling

- **<Entity>**: <description of how active=0 is handled>

---

## Reducer Fields

| Entity | Relevant Fields (for output) |
|---|---|
| ... | field1, field2, ... |

---

## Inverted Indexes

| Index Name | Lookup Direction | Parent FK Field | Purpose |
|---|---|---|---|
| `<name>` | ParentEntity → ChildEntities | Child.fk_field | explanation |

---

## Additional Requirements

<Any extra requirements the user specified, or "None.">
```

### Required Mermaid Diagrams

Include all diagrams inside the `requirement.md`, placed after the Service section and before Entity Relationships. Use the following:

**Diagram 1 — Entity Topology & Relationships** (`flowchart TD`)

Show all entities as nodes. Draw edges for each FK relationship with cardinality labels and FK field names. Include the root entity highlighted differently (use `:::root` style or a distinct shape).

```
flowchart TD
    classDef root fill:#4a90d9,stroke:#2c5f8a,color:#fff
    Animal:::root
    Contact -->|"1:N\nclient_contact"| Animal
    ...
```

**Diagram 2 — Output Field Provenance** (`flowchart LR`)

Show source entity fields on the left flowing into output fields on the right. Group by source entity. Use subgraphs for clarity.

```
flowchart LR
    subgraph Animal["Animal (input)"]
        a_uid["uid"]
        a_name["name"]
        ...
    end
    subgraph Output["Animal (output)"]
        o_id["id"]
        o_name["name"]
        ...
    end
    a_uid -->|"direct copy"| o_id
    a_name -->|"direct copy"| o_name
    ...
```

**Diagram 3 — Propagation Chain** (`flowchart LR`) — only if the chain is non-trivial (more than 2 hops)

Show how changes in leaf entities cascade to the root entity through the chain.

---

## Output Location

Write `requirements.md` to the output directory. By default, use `./generated/.agent/requirements.md`. The user may override this path.

After writing, show the user a brief summary of what was generated and ask if any sections need revision.
