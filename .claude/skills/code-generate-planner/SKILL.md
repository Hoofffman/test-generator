---
name: code-generate-planner
description: Generate a code generation plan (plan.md) from a requirements document and entity schemas (proto files). Analyzes entity relationships, builds a dependency tree from propagation chains, determines generation order (root first, then branches leaf-to-root), and classifies each step by relationship type (root, leaf, OneToOne, OneToMany, junction). Maps each step to the appropriate generation skill. Use when user provides a requirements doc and schema files and needs to plan entity code generation order, or says "generate plan", "create generation plan", "plan the generation", or "code generation order".
---

# Code Generate Planner

## Inputs

Require from the user before starting:

1. **Requirements document** - markdown file with:
   - `## Root Entity` section
   - `## Entity Relationships` table (Parent, Child, Relationship, FK Field, Notes)
   - `## Propagation Chain` section (paths from leaf → root)

2. **Schema files** - store proto (input entities) and out proto (output message)

## Algorithm

### Phase 1: Parse Requirements

Extract:
1. **Root entity** from `## Root Entity`
2. **Entity relationships** from `## Entity Relationships` table — capture: parent, child, cardinality (1:N or N:1), FK field, notes
3. **Propagation chains** from `## Propagation Chain` — each line is a path from leaf → root
4. **Junction tables** — entities noted as junction tables in the relationships table, or entities with two FK fields pointing to two different parent entities

### Phase 2: Build Entity Tree

Construct a tree rooted at the root entity:
- Each propagation chain defines a path from leaf to root
- Entities closer to root are "higher", leaves are the lowest
- Mark junction tables explicitly

### Phase 3: Extract Unique Branches

1. Collect all propagation chains as branches
2. Remove any chain that is a strict suffix of a longer chain (it's already covered)
3. Sort remaining branches by depth (longest first)

### Phase 4: Generate Ordered Steps

**Step 1**: Root entity, classification = `root`

**Steps 2+**: Process branches in sorted order. For each branch, iterate leaf → root:

| Entity State | Action |
|---|---|
| Not yet seen | Add generation step |
| Already seen, but has NEW child relationship from this branch | Add update/wiring step |
| Already seen, relationship already wired | Skip |

At each branch end: if the direct child of root in this branch has NOT been wired into root yet, add a root wiring step. If it was already wired by a previous branch, skip.

### Phase 5: Classify Each Step

| Condition | Classification |
|---|---|
| Root entity initial generation | `root` |
| No children below it in the tree | `leaf` |
| Junction table (M:N link between two entities) | `junction` |
| Current entity holds FK to child (N:1 in table) → single lookup | `OneToOne` |
| Child holds FK to current entity (1:N in table) → multiple children | `OneToMany` |

**1:1 vs 1:N determination** — check the Entity Relationships table:
- Current entity is "Child Entity" column with FK pointing to the child being wired → `OneToOne`
- Current entity is "Parent Entity" column, child has FK pointing to it → `OneToMany`

### Phase 6: Map to Skills

Assign a skill to each step using the mapping table below.

## Skill Mapping

| Classification | Skill | Notes |
|---|---|---|
| root | /root-entity-writer | Generates project skeleton with root entity |
| leaf | TBD | |
| junction | TBD | |
| OneToOne | TBD | |
| OneToMany | TBD | |

Update this table as new generation skills are developed.

## Output

Write plan to `./generated/.agent/plan.md` (or user-specified path).

See [references/example-plan.md](references/example-plan.md) for a complete example based on the animal-owner-joiner.

### Plan Structure

The plan.md must contain these sections:

1. **Header** — service name
2. **Entity Tree** — ASCII tree with relationship annotations
3. **Propagation Branches** — numbered, sorted by depth (longest first)
4. **Generation Steps** — table with: Step, Entity, Classification, Skill, Branch, Child Entity, Notes
5. **Skill Mapping** — current mapping table snapshot

### Important Edge Cases

- **Multiple FK relationships** between same entity pair (e.g., Contact → Address via both `address_physical_id` and `address_postal_id`): treat as ONE entity with ONE wiring step, note both FK fields
- **Junction tables**: classified as `junction`, not `OneToOne` or `OneToMany`. The entity above a junction table in the tree has a `OneToMany` relationship with it
- **Gating entities**: note in the plan (e.g., Animal gates Contact emission). Classification is still based on cardinality
- **Shared intermediate entities**: when an entity appears in multiple branches, generate it on first occurrence, add update steps for new relationships in later branches
