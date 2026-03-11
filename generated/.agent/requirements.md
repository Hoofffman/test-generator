# Joiner Requirements

## Service

- **Name**: `animal-owner-joiner`
- **Description**: Joins Contact, Address, Hospital, EmailPhone, and related lookup entities from multiple Kafka input topics into a single denormalized `AnimalOwner` message emitted to a sink topic. A Contact is only emitted as an AnimalOwner when at least one Animal references it.

---

## Entity Topology & Relationships

```mermaid
flowchart TD
    classDef root fill:#4a90d9,stroke:#2c5f8a,color:#fff
    classDef junction fill:#f5a623,stroke:#c47d1a,color:#fff

    Contact:::root

    Animal -->|"N:1\ncontact_id"| Contact
    EmailPhone -->|"N:1\ncontact_id"| Contact
    Contact -->|"N:1\nhospital_id"| Hospital
    Contact -->|"N:1\naddress_physical_id"| Address
    Contact -->|"N:1\naddress_postal_id"| Address
    Contact -->|"N:1\ntitle_id"| ContactTitle
    Address -->|"N:1\ncountry_id"| Country
    EmailPhone -->|"N:1\ntype_id"| EmailPhoneType
    EmailPhoneSubscriptionGroup:::junction -->|"N:1\nemail_phone_id"| EmailPhone
    EmailPhoneSubscriptionGroup -->|"N:1\nsubscription_group_id"| SubscriptionGroup
```

## Output Field Provenance

```mermaid
flowchart LR
    subgraph Contact_in["Contact (input)"]
        c_uid["uid"]
        c_id["id"]
        c_active["active"]
        c_first["first_name"]
        c_last["last_name"]
        c_dob["date_of_birth"]
        c_notes["notes"]
        c_code["code"]
        c_created["created_at"]
        c_updated["updated_at"]
    end

    subgraph Header["Kafka Header"]
        h_site_uid["site_uid"]
        h_entity_id["entity_id"]
    end

    subgraph Hospital_in["Hospital (input)"]
        h_uid["uid"]
        h_sap["sap_id"]
    end

    subgraph ContactTitle_in["ContactTitle (input)"]
        ct_name["name"]
    end

    subgraph Address_in["Address (input)"]
        a_active["active"]
        a_street1["street1"]
        a_street2["street2"]
        a_suburb["suburb"]
        a_city["city"]
        a_state["state"]
        a_postal["postal_code"]
    end

    subgraph Country_in["Country (input)"]
        co_iso["isoname"]
    end

    subgraph EmailPhone_in["EmailPhone (input)"]
        ep_active["active"]
        ep_name["name"]
        ep_content["content"]
        ep_preferred["preferred"]
    end

    subgraph EmailPhoneType_in["EmailPhoneType (input)"]
        ept_name["name"]
    end

    subgraph SubscriptionGroup_in["SubscriptionGroup (input)"]
        sg_name["name"]
    end

    subgraph Output["AnimalOwner (output)"]
        o_id["id"]
        o_legacy["legacy_id"]
        o_status["status"]
        o_first["first_name"]
        o_last["last_name"]
        o_title["title"]
        o_dob["date_of_birth"]
        o_notes["notes"]
        o_code["code"]
        o_created["created_at"]
        o_modified["modified_at"]
        o_pims["source.pims"]
        o_org["source.organization_id"]
        o_sap["source.sap_id"]
        o_hosp["primary_hospital_id"]
        o_addr["addresses[]"]
        o_cm["contact_method[]"]
    end

    c_uid -->|"direct"| o_id
    h_entity_id -->|"direct"| o_legacy
    c_active -->|"1→ACTIVE\n0→INACTIVE"| o_status
    c_first -->|"direct"| o_first
    c_last -->|"direct"| o_last
    ct_name -->|"via title_id"| o_title
    c_dob -->|"epoch→Date"| o_dob
    c_notes -->|"direct"| o_notes
    c_code -->|"direct"| o_code
    c_created -->|"epoch→Timestamp"| o_created
    c_updated -->|"max of all\nupdated_at"| o_modified
    h_uid -->|"via hospital_id"| o_hosp
    h_site_uid -->|"header"| o_org
    h_sap -->|"via hospital_id"| o_sap
```

## Propagation Chain

```mermaid
flowchart LR
    SubscriptionGroup --> EmailPhoneSubscriptionGroup --> EmailPhone --> Contact["Contact (ROOT)"]
    EmailPhoneType --> EmailPhone
    Country --> Address --> Contact
    Hospital --> Contact
    ContactTitle --> Contact
    Animal --> Contact
```

---

## Root Entity

- **Entity**: `Contact`
- A Contact is only emitted as an `AnimalOwner` when at least one `Animal` references it via `contact_id`. The Animal entity acts as a trigger/gating entity.

---

## Entity Relationships

| Parent Entity | Child Entity | Relationship | FK Field in Child | Notes |
|---|---|---|---|---|
| Contact | Animal | 1:N | `contact_id` (`animaldata_clientcontact`) | Animal references its owner Contact. Gating entity — Contact is only emitted when ≥1 Animal exists. |
| Contact | EmailPhone | 1:N | `contact_id` (`emailphonedata_contact`) | EmailPhones belong to a Contact |
| Hospital | Contact | N:1 | `hospital_id` (`contactdata_hospital`) | Contact references Hospital |
| Address | Contact | N:1 | `address_physical_id` (`contactdata_physicaladdress`) | Contact's physical address. Multiple contacts can share an address. |
| Address | Contact | N:1 | `address_postal_id` (`contactdata_postaladdress`) | Contact's postal address. Multiple contacts can share an address. |
| ContactTitle | Contact | N:1 | `title_id` (`contactdata_title`) | Contact references ContactTitle. Multiple contacts can share a title. |
| Country | Address | N:1 | `country_id` (`addressdata_country`) | Address references Country. Nullable (`google.protobuf.Int64Value`). |
| EmailPhoneType | EmailPhone | N:1 | `type_id` (`emailphonedata_type`) | EmailPhone references EmailPhoneType |
| EmailPhone | EmailPhoneSubscriptionGroup | 1:N | `email_phone_id` (`emailphonesubscriptiongroupdata_emailphone`) | Junction table (child side) |
| SubscriptionGroup | EmailPhoneSubscriptionGroup | 1:N | `subscription_group_id` (`emailphonesubscriptiongroupdata_subscriptiongroup`) | Junction table (child side) |

---

## Propagation Chain

Describes how changes in each entity cascade to the root entity (Contact) for re-assembly and re-emission.

    Contact → [ROOT] (direct change to the root entity)
    Animal → [ROOT] (Animal arrival/tombstone triggers Contact emission/tombstone)
    Hospital → Contact [ROOT] (via Contact.hospital_id)
    Address → Contact [ROOT] (via Contact.address_physical_id or address_postal_id)
    ContactTitle → Contact [ROOT] (via Contact.title_id)
    Country → Address → Contact [ROOT] (via Address.country_id → Contact.address_*_id)
    EmailPhone → Contact [ROOT] (via EmailPhone.contact_id)
    EmailPhoneType → EmailPhone → Contact [ROOT] (via EmailPhone.type_id → EmailPhone.contact_id)
    EmailPhoneSubscriptionGroup → EmailPhone → Contact [ROOT] (via junction email_phone_id → EmailPhone.contact_id)
    SubscriptionGroup → EmailPhoneSubscriptionGroup → EmailPhone → Contact [ROOT] (via junction subscription_group_id → email_phone_id → contact_id)

---

## Output Field Mapping

| Output Field | Source Entity | Source Field | Transform |
|---|---|---|---|
| `AnimalOwner.id` | Contact | `uid` | direct copy |
| `AnimalOwner.legacy_id` | Kafka header | `key.Id` | direct copy (equals Contact.id) |
| `AnimalOwner.status` | Contact | `active` | `1` → `STATUS_ACTIVE`, `0` → `STATUS_INACTIVE` |
| `AnimalOwner.first_name` | Contact | `first_name` | direct copy |
| `AnimalOwner.last_name` | Contact | `last_name` | direct copy |
| `AnimalOwner.title` | ContactTitle | `name` | FK lookup via `Contact.title_id` |
| `AnimalOwner.date_of_birth` | Contact | `date_of_birth` | int64 unix epoch → `google.type.Date` |
| `AnimalOwner.notes` | Contact | `notes` | direct copy |
| `AnimalOwner.code` | Contact | `code` | direct copy |
| `AnimalOwner.created_at` | Contact | `created_at` | int64 unix epoch → `google.protobuf.Timestamp` |
| `AnimalOwner.modified_at` | All entities | `updated_at` | Maximum of Contact.updated_at and all related entities' updated_at → `google.protobuf.Timestamp` |
| `AnimalOwner.primary_hospital_id` | Hospital | `uid` | FK lookup via `Contact.hospital_id` |
| `Source.pims` | — | — | Hardcoded `PIMS_EZYVET` |
| `Source.organization_id` | Kafka header | `site_uid` | Root entity (Contact) topic header |
| `Source.sap_id` | Hospital | `sap_id` | FK lookup via `Contact.hospital_id` |
| `Address.type` | Contact FK | — | Determined by FK: `address_physical_id` → `ADDRESS_TYPE_PHYSICAL`, `address_postal_id` → `ADDRESS_TYPE_POSTAL` |
| `Address.status` | Address | `active` | `1` → `STATUS_ACTIVE`, `0` → `STATUS_INACTIVE` |
| `Address.line_1` | Address | `street1` | direct copy |
| `Address.line_2` | Address | `street2` | direct copy |
| `Address.line_3` | Address | `suburb` | direct copy |
| `Address.city` | Address | `city` | direct copy |
| `Address.state_province` | Address | `state` | direct copy |
| `Address.postal_code` | Address | `postal_code` | direct copy |
| `Address.country` | Country | `isoname` | FK lookup via `Address.country_id` |
| `ContactMethod.name` | EmailPhone | `name` | direct copy |
| `ContactMethod.status` | EmailPhone | `active` | `1` → `STATUS_ACTIVE`, `0` → `STATUS_INACTIVE` |
| `ContactMethod.type` | EmailPhoneType | `name` | `"Email"` → `CONTACT_METHOD_TYPE_EMAIL`; `"Mobile"`, `"Landline"`, `"Fax"` → `CONTACT_METHOD_TYPE_PHONE` |
| `ContactMethod.phone_type` | EmailPhoneType | `name` | `"Mobile"` → `PHONE_TYPE_MOBILE`, `"Landline"` → `PHONE_TYPE_LANDLINE`, `"Fax"` → `PHONE_TYPE_FAX`; otherwise `PHONE_TYPE_UNSPECIFIED` |
| `ContactMethod.content` | EmailPhone | `content` | direct copy |
| `ContactMethod.preferred` | EmailPhone | `preferred` | uint32 → bool: `== 1` → `true` |
| `ContactMethod.subscriptions[].name` | SubscriptionGroup | `name` | FK lookup via EmailPhoneSubscriptionGroup junction (email_phone_id + subscription_group_id) |

> **Convention**: `Source.organization_id` is sourced from the root entity's Kafka topic header (`site_uid`), not from any store entity field.

---

## Filtering Rules

- **Contact**: Contacts with empty UID (`uid == ""`) are dropped and not processed. No filtering based on `active` flag.
- **All other entities**: No filtering at ingest — all records are stored regardless of `active` status.

---

## Tombstone Behavior

- **Default**: Non-root entity tombstones invalidate the local index (`index.InvalidatePrefix(key)`) but do **not** trigger re-emission of the related Contact/AnimalOwner.
- **Animal**: Special behavior — if an Animal is deleted and the Contact has no remaining Animals, a **tombstone is sent** for that AnimalOwner (the Contact is no longer an AnimalOwner).
- **EmailPhone**: Exception to default — when an EmailPhone is deleted (tombstone), the consumer detects that the old FK (`contactFK(key, &persisted)`) differs from nil (`contactFK(key, val)` where `val` is nil), triggering **re-emission** of the previously associated Contact. The Contact is re-assembled without the deleted EmailPhone in its `contact_method[]`.
- **Contact**: Tombstone for the root entity produces a tombstone on the output topic.

---

## Active Flag Handling

- **Contact**: `active=0` → included in output with `STATUS_INACTIVE` (not excluded).
- **Address**: `active=0` → included in output with `STATUS_INACTIVE` (not excluded).
- **EmailPhone**: `active=0` → included in output with `STATUS_INACTIVE` (not excluded).
- **EmailPhoneSubscriptionGroup**: If `active=0`, the subscription link is **excluded** from the output (not included).
- **SubscriptionGroup**: If `active=0`, the subscription is **excluded** from the output (not included).
- **Hospital, ContactTitle, Country, EmailPhoneType**: `active` flags on these lookup entities are **not mapped to output** — changes to their `active` field do not trigger re-emission.

---

## Reducer Fields

The OutputReducer hashes the **entire serialized AnimalOwner message**. Any change to any output field triggers re-emission. There is no per-entity field relevance filter.

| Entity | Relevant Fields (contribute to output hash) |
|---|---|
| Contact | uid, active, first_name, last_name, date_of_birth, notes, code, created_at, updated_at |
| Hospital | uid, sap_id |
| ContactTitle | name |
| Address | active, street1, street2, suburb, city, state, postal_code |
| Country | isoname |
| EmailPhone | active, name, content, preferred, updated_at |
| EmailPhoneType | name |
| EmailPhoneSubscriptionGroup | active |
| SubscriptionGroup | active, name |

**Irrelevant fields** (changes do NOT trigger re-emission):
- Internal numeric `id` fields not mapped to output
- `active` flags on lookup entities (Hospital, ContactTitle, Country, EmailPhoneType)
- `uid` on Address (not mapped to output)
- `updated_at` on non-Contact entities only contributes via `modified_at` (max of all updated_at values); if a non-Contact entity's updated_at increases but is still less than the current max, no change occurs.

---

## Inverted Indexes

| Index Name | Lookup Direction | FK Field | Purpose |
|---|---|---|---|
| `animal_contact` | Contact → Animals | `Animal.contact_id` | Find all Animals for a Contact to determine if Contact qualifies as AnimalOwner |
| `emailphone_contact` | Contact → EmailPhones | `EmailPhone.contact_id` | Find all EmailPhones for a Contact during assembly |
| `contact_hospital` | Hospital → Contacts | `Contact.hospital_id` | Propagate Hospital changes to affected Contacts |
| `contact_address_physical` | Address → Contacts | `Contact.address_physical_id` | Propagate physical Address changes to affected Contacts |
| `contact_address_postal` | Address → Contacts | `Contact.address_postal_id` | Propagate postal Address changes to affected Contacts |
| `contact_title` | ContactTitle → Contacts | `Contact.title_id` | Propagate ContactTitle changes to affected Contacts |
| `address_country` | Country → Addresses | `Address.country_id` | Propagate Country changes to affected Addresses (then to Contacts) |
| `emailphone_type` | EmailPhoneType → EmailPhones | `EmailPhone.type_id` | Propagate EmailPhoneType changes to affected EmailPhones (then to Contacts) |
| `epsg_emailphone` | EmailPhone → EmailPhoneSubscriptionGroups | `EmailPhoneSubscriptionGroup.email_phone_id` | Find subscription group links for an EmailPhone |
| `epsg_subscriptiongroup` | SubscriptionGroup → EmailPhoneSubscriptionGroups | `EmailPhoneSubscriptionGroup.subscription_group_id` | Propagate SubscriptionGroup changes to affected junction records (then to EmailPhones, then to Contacts) |

---

## Additional Requirements

- **Data Quality Limits**:
  - Max **500 contact methods** per Contact. If exceeded, the Contact is not emitted and a warning is logged.
  - Max **200 subscription groups** per EmailPhone. If exceeded, the EmailPhone assembly returns `nil`.

- **Missing Dependency Handling**: If any required FK lookup fails to find the entity, assembly is skipped for that Contact (returns `nil, false, nil`). The Contact will be re-assembled when the missing entity arrives.

- **Unknown EmailPhoneType Error**: If `EmailPhoneType.name` does not match `"Email"`, `"Fax"`, `"Mobile"`, or `"Landline"`, an error is returned and Contact assembly fails.

- **Output Key**: The Kafka output key is `Contact.uid` (string), not the composite key used internally.

- **Schema Registry Headers**: Output messages include `__value_schema_id` and `__value_schema_id_pretty` headers from the configured `SinkSchemaGUID`.

- **Partitioning**: Single-partition processing per site ensures consistency but limits parallelism.

- **No Custom Transforms**: No additional data enrichment beyond the FK lookups described above.
