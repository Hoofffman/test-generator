# Example Plan: animal-owner-joiner

This is the expected plan.md output for the animal-owner-joiner requirements document.

---

# Code Generation Plan: animal-owner-joiner

## Entity Tree

```
Contact (ROOT)
├── Animal (1:N, gating)
├── EmailPhone (1:N)
│   ├── EmailPhoneType (N:1 lookup)
│   └── EmailPhoneSubscriptionGroup (1:N, junction)
│       └── SubscriptionGroup (N:1 lookup)
├── Hospital (N:1 lookup)
├── Address (N:1 lookup)
│   └── Country (N:1 lookup)
└── ContactTitle (N:1 lookup)
```

## Propagation Branches

Sorted by depth (longest first). Shorter chains that are strict suffixes of longer chains are merged.

1. SubscriptionGroup → EmailPhoneSubscriptionGroup → EmailPhone → Contact (depth 4)
2. EmailPhoneType → EmailPhone → Contact (depth 3)
3. Country → Address → Contact (depth 3)
4. Animal → Contact (depth 2)
5. Hospital → Contact (depth 2)
6. ContactTitle → Contact (depth 2)

## Generation Steps

| Step | Entity | Classification | Skill | Branch | Child Entity | Notes |
|------|--------|---------------|-------|--------|-------------|-------|
| 1 | Contact | root | /root-entity-writer | — | — | Root entity, generates project skeleton |
| 2 | SubscriptionGroup | leaf | TBD | 1 | — | Leaf node |
| 3 | EmailPhoneSubscriptionGroup | junction | TBD | 1 | SubscriptionGroup | Junction table (M:N between EmailPhone and SubscriptionGroup) |
| 4 | EmailPhone | OneToMany | TBD | 1 | EmailPhoneSubscriptionGroup | 1:N — EmailPhone referenced by EPSG.email_phone_id |
| 5 | Contact | OneToMany | TBD | 1 | EmailPhone | Root wiring — 1:N — Contact referenced by EmailPhone.contact_id |
| 6 | EmailPhoneType | leaf | TBD | 2 | — | Leaf node |
| 7 | EmailPhone | OneToOne | TBD | 2 | EmailPhoneType | Update existing — add 1:1 lookup via EmailPhone.type_id |
| 8 | Country | leaf | TBD | 3 | — | Leaf node |
| 9 | Address | OneToOne | TBD | 3 | Country | 1:1 — Address.country_id → Country |
| 10 | Contact | OneToOne | TBD | 3 | Address | Root wiring — 1:1 via Contact.address_physical_id and address_postal_id |
| 11 | Animal | leaf | TBD | 4 | — | Leaf node, gating entity |
| 12 | Contact | OneToMany | TBD | 4 | Animal | Root wiring — 1:N — Contact referenced by Animal.contact_id (gating) |
| 13 | Hospital | leaf | TBD | 5 | — | Leaf node |
| 14 | Contact | OneToOne | TBD | 5 | Hospital | Root wiring — 1:1 via Contact.hospital_id |
| 15 | ContactTitle | leaf | TBD | 6 | — | Leaf node |
| 16 | Contact | OneToOne | TBD | 6 | ContactTitle | Root wiring — 1:1 via Contact.title_id |

### Why this order

- **Step 1**: Contact (root) always first — generates the project skeleton
- **Branch 1** (steps 2–5): Longest branch, starts at deepest leaf (SubscriptionGroup), builds up through junction table → EmailPhone → Contact wiring
- **Branch 2** (steps 6–7): Shares EmailPhone with Branch 1. Only EmailPhoneType is new (leaf), then EmailPhone gets an update step to add the EPType lookup. Contact already wired for EmailPhone in step 5, so root wiring is skipped.
- **Branch 3** (steps 8–10): Country (leaf) → Address (1:1 lookup) → Contact wiring for Address
- **Branches 4–6** (steps 11–16): Simple depth-2 branches — leaf entity → root wiring

## Skill Mapping

| Classification | Skill | Notes |
|---|---|---|
| root | /root-entity-writer | Generates project skeleton with root entity |
| leaf | TBD | |
| junction | TBD | |
| OneToOne | TBD | |
| OneToMany | TBD | |
