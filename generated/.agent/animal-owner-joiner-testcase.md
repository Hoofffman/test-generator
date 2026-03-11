# Animal Owner Joiner Test Cases

Comprehensive test cases for the Contact (AnimalOwner) stream joiner.

> **Note:** All entity IDs in test data start from 1. id=0 is never used.

---

## Summary

### Coverage Overview

| # | Category | Test Count |
|---|----------|------------|
| 1 | Contact Direct Changes | 6 |
| 2 | Animal (Gating Entity) Changes | 5 |
| 3 | Hospital Changes | 4 |
| 4 | ContactTitle Changes | 4 |
| 5 | Country Changes | 4 |
| 6 | EmailPhoneType Changes | 4 |
| 7 | SubscriptionGroup Changes | 4 |
| 8 | Address Changes | 5 |
| 9 | EmailPhone Changes | 5 |
| 10 | EmailPhoneSubscriptionGroup Junction Changes | 5 |
| 11 | Foreign Key Update Scenarios | 6 |
| 12 | Cascading Propagation Scenarios | 5 |
| 13 | Null/Missing FK Scenarios | 5 |
| 14 | Delete/Tombstone Scenarios | 8 |
| 15 | Out-of-Order Message Scenarios | 5 |
| 16 | Multiple Entity Relationship Scenarios | 4 |
| 17 | Many-to-Many Relationship Scenarios | 4 |
| 18 | Complex Real-World Scenarios | 4 |
| 19 | Irrelevant Field Update Scenarios | 7 |
| 20 | Active Flag Filtering Scenarios | 7 |
| | **Total** | **99** |

### Trigger × Outcome Matrix

| Entity | Insert → outputs | Update (relevant) → outputs | Update (irrelevant) → outputs | Delete/Tombstone → outputs |
|--------|-----------------|----------------------------|-------------------------------|---------------------------|
| Contact (root) | 1 (if ≥1 Animal exists) | 1 | 0 | 1 tombstone |
| Animal (gate) | 1 (triggers Contact emission) | N/A (no relevant output fields) | N/A | 0 (not last) or 1 tombstone (last) |
| Hospital | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| ContactTitle | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| Address | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| Country | 0 (no refs) or propagates via Address | N (per Address → Contact chain) | 0 | 0 (non-root tombstone) |
| EmailPhone | 1 (per parent Contact) | 1 (per parent Contact) | 0 | 1 (re-emits parent Contact without deleted EmailPhone) |
| EmailPhoneType | 0 (no refs) or N (fan-out) | N (per EmailPhone → Contact chain) | 0 | 0 (non-root tombstone) |
| EmailPhoneSubscriptionGroup | 1 (per EmailPhone → Contact chain) | 1 (active flag) | 0 | 0 (non-root tombstone) |
| SubscriptionGroup | 0 (no refs) or N (fan-out) | N (per EPSG → EP → Contact chain) | 0 | 0 (non-root tombstone) |

### Propagation Chain Summary

```
Hospital → Contact [ROOT]
ContactTitle → Contact [ROOT]
Country → Address → Contact [ROOT]
EmailPhoneType → EmailPhone → Contact [ROOT]
SubscriptionGroup → EmailPhoneSubscriptionGroup → EmailPhone → Contact [ROOT]
Animal → Contact [ROOT] (gating)
```

---

## Table of Contents

1. [Contact Direct Changes](#1-contact-direct-changes)
2. [Animal (Gating Entity) Changes](#2-animal-gating-entity-changes)
3. [Hospital Changes](#3-hospital-changes)
4. [ContactTitle Changes](#4-contacttitle-changes)
5. [Country Changes](#5-country-changes)
6. [EmailPhoneType Changes](#6-emailphonetype-changes)
7. [SubscriptionGroup Changes](#7-subscriptiongroup-changes)
8. [Address Changes](#8-address-changes)
9. [EmailPhone Changes](#9-emailphone-changes)
10. [EmailPhoneSubscriptionGroup Junction Changes](#10-emailphonesubscriptiongroup-junction-changes)
11. [Foreign Key Update Scenarios](#11-foreign-key-update-scenarios)
12. [Cascading Propagation Scenarios](#12-cascading-propagation-scenarios)
13. [Null/Missing FK Scenarios](#13-nullmissing-fk-scenarios)
14. [Delete/Tombstone Scenarios](#14-deletetombstone-scenarios)
15. [Out-of-Order Message Scenarios](#15-out-of-order-message-scenarios)
16. [Multiple Entity Relationship Scenarios](#16-multiple-entity-relationship-scenarios)
17. [Many-to-Many Relationship Scenarios](#17-many-to-many-relationship-scenarios)
18. [Complex Real-World Scenarios](#18-complex-real-world-scenarios)
19. [Irrelevant Field Update Scenarios](#19-irrelevant-field-update-scenarios)
20. [Active Flag Filtering Scenarios](#20-active-flag-filtering-scenarios)

---

## 1. Contact Direct Changes

### 1.1 Insert Contact with Existing Animal

**Scenario:** A new Contact is inserted and an Animal already references it via contact_id — the Contact qualifies as an AnimalOwner.

**Preconditions:**
- Animal(id=1, contact_id=1) exists in store
- Hospital(id=1, uid="hosp-uid-1", sap_id="SAP001") exists in store
- No Contact with id=1 exists yet

**Input:** Contact INSERT — id=1, uid="contact-uid-1", active=1, first_name="Alice", last_name="Smith", hospital_id=1, created_at=1700000000, updated_at=1700000000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with id="contact-uid-1", status=STATUS_ACTIVE, first_name="Alice", last_name="Smith", primary_hospital_id="hosp-uid-1", source.sap_id="SAP001", source.pims=PIMS_EZYVET

---

### 1.2 Insert Contact Without Any Animal (Gating Prevents Emission)

**Scenario:** A new Contact is inserted but no Animal references it — the Contact is not emitted.

**Preconditions:**
- No Animal with contact_id=2 exists
- Hospital(id=1) exists in store

**Input:** Contact INSERT — id=2, uid="contact-uid-2", active=1, first_name="Bob", last_name="Jones", hospital_id=1

**Expected Output:**
- **0 messages** — Contact is stored but not emitted because no Animal references it (gating)

---

### 1.3 Update Contact Relevant Field (first_name)

**Scenario:** A Contact's first_name is updated — the output changes and is re-emitted.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", first_name="Alice") exists, with ≥1 Animal referencing it
- Previously emitted AnimalOwner with first_name="Alice"

**Input:** Contact UPDATE — id=1, first_name="Alicia" (changed), updated_at=1700001000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with first_name="Alicia", modified_at=1700001000

---

### 1.4 Update Contact Status (active 1→0)

**Scenario:** A Contact is deactivated — it is still emitted with STATUS_INACTIVE (not excluded).

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", active=1) exists, with ≥1 Animal referencing it
- Previously emitted with STATUS_ACTIVE

**Input:** Contact UPDATE — id=1, active=0, updated_at=1700002000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with status=STATUS_INACTIVE, modified_at=1700002000

---

### 1.5 Insert Contact with Empty UID (Filtered)

**Scenario:** A Contact with empty UID is inserted — it is dropped and not processed.

**Preconditions:**
- Animal(id=1, contact_id=3) exists in store

**Input:** Contact INSERT — id=3, uid="", active=1, first_name="Ghost", last_name="User"

**Expected Output:**
- **0 messages** — Contact with empty UID is dropped at ingest

---

### 1.6 Update Contact Date Fields (date_of_birth, created_at)

**Scenario:** Contact's date_of_birth and created_at are updated — both are relevant fields that change output.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", date_of_birth=946684800, created_at=1700000000) exists, with ≥1 Animal
- Previously emitted AnimalOwner

**Input:** Contact UPDATE — id=1, date_of_birth=978307200, created_at=1700000500, updated_at=1700003000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with date_of_birth reflecting epoch 978307200 as google.type.Date, created_at reflecting 1700000500 as Timestamp, modified_at=1700003000

---

## 2. Animal (Gating Entity) Changes

### 2.1 First Animal Insert Triggers Contact Emission

**Scenario:** The first Animal referencing a Contact is inserted — this triggers the Contact to be emitted as AnimalOwner for the first time.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", active=1, first_name="Alice", hospital_id=1) exists in store (not yet emitted because no Animal)
- Hospital(id=1, uid="hosp-uid-1") exists in store
- No Animal with contact_id=1 exists

**Input:** Animal INSERT — id=1, contact_id=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- Full AnimalOwner assembled from Contact id=1 with all related entities

---

### 2.2 Additional Animal Insert for Same Contact

**Scenario:** A second Animal referencing the same Contact is inserted — the Contact was already emitted. The assembled output is unchanged.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists, already emitted as AnimalOwner
- Animal(id=1, contact_id=1) exists

**Input:** Animal INSERT — id=2, contact_id=1

**Expected Output:**
- **0 messages** — OutputReducer deduplication suppresses because the assembled AnimalOwner is identical (Animal data does not appear in output fields)

---

### 2.3 Animal Tombstone — Last Animal Deleted

**Scenario:** The only Animal referencing a Contact is deleted — a tombstone is sent for the AnimalOwner.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists
- Animal(id=1, contact_id=1) is the only Animal for this Contact
- AnimalOwner was previously emitted

**Input:** Animal DELETE (tombstone) — id=1

**Expected Output:**
- **1 tombstone** on sink topic
- Key: "contact-uid-1", value: null

---

### 2.4 Animal Tombstone — Not Last Animal

**Scenario:** One of multiple Animals referencing a Contact is deleted — the Contact still has remaining Animals, so no tombstone is sent.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists
- Animal(id=1, contact_id=1) and Animal(id=2, contact_id=1) both exist

**Input:** Animal DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — Contact still has Animal(id=2), so it remains a valid AnimalOwner. OutputReducer deduplication suppresses since assembled output is unchanged.

---

### 2.5 Animal Insert for Contact That Doesn't Exist Yet

**Scenario:** An Animal arrives before its referenced Contact — the Animal is stored but no output is produced.

**Preconditions:**
- No Contact with id=5 exists in store

**Input:** Animal INSERT — id=3, contact_id=5

**Expected Output:**
- **0 messages** — Contact not yet in store, nothing to assemble

---

## 3. Hospital Changes

### 3.1 Hospital Insert — No Referencing Contacts

**Scenario:** A new Hospital is inserted but no Contact references it yet.

**Preconditions:**
- No Contact has hospital_id=2

**Input:** Hospital INSERT — id=2, uid="hosp-uid-2", sap_id="SAP002", active=1

**Expected Output:**
- **0 messages** — no Contact references this Hospital

---

### 3.2 Hospital Insert — With Pre-Existing Referencing Contact (Late Arrival)

**Scenario:** A Hospital arrives after a Contact already references it via hospital_id — the Contact is now fully resolvable and is emitted.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", hospital_id=3) exists with ≥1 Animal, but was not emitted because Hospital(id=3) was missing (FK dependency gate)
- No Hospital with id=3 exists yet

**Input:** Hospital INSERT — id=3, uid="hosp-uid-3", sap_id="SAP003"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with primary_hospital_id="hosp-uid-3", source.sap_id="SAP003"

---

### 3.3 Hospital Update — Relevant Field (sap_id)

**Scenario:** A Hospital's sap_id is updated — all Contacts referencing it are re-emitted.

**Preconditions:**
- Hospital(id=1, sap_id="SAP001") exists
- Contact(id=1, uid="contact-uid-1", hospital_id=1) exists with ≥1 Animal, previously emitted with source.sap_id="SAP001"

**Input:** Hospital UPDATE — id=1, sap_id="SAP999", updated_at=1700005000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with source.sap_id="SAP999", modified_at=max(Contact.updated_at, 1700005000)

---

### 3.4 Hospital Update — Irrelevant Field (active)

**Scenario:** A Hospital's active flag is changed — this field is not mapped to output.

**Preconditions:**
- Hospital(id=1, active=1) exists
- Contact(id=1, hospital_id=1) exists with ≥1 Animal, previously emitted

**Input:** Hospital UPDATE — id=1, active=0, updated_at=1700005500

**Expected Output:**
- **0 messages** — Hospital's `active` flag is not mapped to output. The assembled AnimalOwner is unchanged; OutputReducer deduplication suppresses. (Note: if Hospital.updated_at=1700005500 exceeds the current max updated_at, modified_at would change and 1 message would be emitted. This test assumes Contact.updated_at is already ≥ 1700005500.)

---

## 4. ContactTitle Changes

### 4.1 ContactTitle Insert — No Referencing Contacts

**Scenario:** A new ContactTitle is inserted but no Contact references it.

**Preconditions:**
- No Contact has title_id=5

**Input:** ContactTitle INSERT — id=5, name="Dr."

**Expected Output:**
- **0 messages** — no Contact references this ContactTitle

---

### 4.2 ContactTitle Insert — With Pre-Existing Referencing Contact

**Scenario:** A ContactTitle arrives after a Contact references it — the Contact's output now includes the title.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", title_id=2) exists with ≥1 Animal
- Previously emitted AnimalOwner with title="" (ContactTitle not yet available, FK lookup returned empty)
- No ContactTitle with id=2 exists yet

**Input:** ContactTitle INSERT — id=2, name="Mr."

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with title="Mr."

---

### 4.3 ContactTitle Update — Relevant Field (name)

**Scenario:** A ContactTitle's name is updated — all referencing Contacts are re-emitted.

**Preconditions:**
- ContactTitle(id=1, name="Dr.") exists
- Contact(id=1, uid="contact-uid-1", title_id=1) exists with ≥1 Animal, previously emitted with title="Dr."

**Input:** ContactTitle UPDATE — id=1, name="Prof."

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with title="Prof."

---

### 4.4 ContactTitle Update — Irrelevant Field (active)

**Scenario:** A ContactTitle's active flag is changed — not mapped to output.

**Preconditions:**
- ContactTitle(id=1, active=1) exists
- Contact(id=1, title_id=1) exists with ≥1 Animal, previously emitted

**Input:** ContactTitle UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — ContactTitle's `active` flag is not mapped to output. OutputReducer deduplication suppresses.

---

## 5. Country Changes

### 5.1 Country Insert — No Referencing Addresses

**Scenario:** A new Country is inserted but no Address references it.

**Preconditions:**
- No Address has country_id=10

**Input:** Country INSERT — id=10, isoname="NZL"

**Expected Output:**
- **0 messages** — no Address references this Country

---

### 5.2 Country Insert — With Pre-Existing Address and Contact

**Scenario:** A Country arrives after an Address already references it — the Contact output now includes the country on the address.

**Preconditions:**
- Address(id=1, country_id=5, street1="123 Main St") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted AnimalOwner with address country="" (Country not yet available)

**Input:** Country INSERT — id=5, isoname="AUS"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] contains Address with country="AUS"

---

### 5.3 Country Update — Relevant Field (isoname)

**Scenario:** A Country's isoname is updated — cascades through Address to Contact.

**Preconditions:**
- Country(id=1, isoname="AUS") exists
- Address(id=1, country_id=1) exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted with address country="AUS"

**Input:** Country UPDATE — id=1, isoname="NZL"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] now contains country="NZL"

---

### 5.4 Country Update — Irrelevant Field (active)

**Scenario:** A Country's active flag is updated — not mapped to output.

**Preconditions:**
- Country(id=1, active=1) exists
- Address(id=1, country_id=1) exists
- Contact(id=1, address_physical_id=1) exists with ≥1 Animal, previously emitted

**Input:** Country UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — Country's `active` flag is not mapped to output. OutputReducer deduplication suppresses.

---

## 6. EmailPhoneType Changes

### 6.1 EmailPhoneType Insert — No Referencing EmailPhones

**Scenario:** A new EmailPhoneType is inserted but no EmailPhone references it.

**Preconditions:**
- No EmailPhone has type_id=10

**Input:** EmailPhoneType INSERT — id=10, name="Email"

**Expected Output:**
- **0 messages** — no EmailPhone references this type

---

### 6.2 EmailPhoneType Insert — With Pre-Existing EmailPhone and Contact

**Scenario:** An EmailPhoneType arrives after an EmailPhone already references it — the Contact output now includes properly typed contact methods.

**Preconditions:**
- EmailPhone(id=1, type_id=3, contact_id=1, name="Work Email", content="alice@example.com") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously not emitted or emitted with assembly failure due to missing type
- No EmailPhoneType with id=3 exists yet

**Input:** EmailPhoneType INSERT — id=3, name="Email"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with contact_method[] containing type=CONTACT_METHOD_TYPE_EMAIL, phone_type=PHONE_TYPE_UNSPECIFIED

---

### 6.3 EmailPhoneType Update — Relevant Field (name)

**Scenario:** An EmailPhoneType's name is updated — all referencing EmailPhones and their parent Contacts are re-emitted.

**Preconditions:**
- EmailPhoneType(id=1, name="Mobile") exists
- EmailPhone(id=1, type_id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with contact method type=CONTACT_METHOD_TYPE_PHONE, phone_type=PHONE_TYPE_MOBILE

**Input:** EmailPhoneType UPDATE — id=1, name="Landline"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now contains phone_type=PHONE_TYPE_LANDLINE

---

### 6.4 EmailPhoneType Update — Irrelevant Field (active)

**Scenario:** An EmailPhoneType's active flag is changed — not mapped to output.

**Preconditions:**
- EmailPhoneType(id=1, active=1) exists
- EmailPhone(id=1, type_id=1, contact_id=1) exists
- Contact(id=1) exists with ≥1 Animal, previously emitted

**Input:** EmailPhoneType UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — EmailPhoneType's `active` flag is not mapped to output. OutputReducer deduplication suppresses.

---

## 7. SubscriptionGroup Changes

### 7.1 SubscriptionGroup Insert — No Referencing Junction Records

**Scenario:** A new SubscriptionGroup is inserted but no EmailPhoneSubscriptionGroup references it.

**Preconditions:**
- No EmailPhoneSubscriptionGroup has subscription_group_id=10

**Input:** SubscriptionGroup INSERT — id=10, name="Marketing", active=1

**Expected Output:**
- **0 messages** — no junction record references this SubscriptionGroup

---

### 7.2 SubscriptionGroup Insert — With Pre-Existing Junction Chain

**Scenario:** A SubscriptionGroup arrives after a junction record already references it — cascades through EPSG → EmailPhone → Contact.

**Preconditions:**
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=5, active=1) exists
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- No SubscriptionGroup with id=5 exists yet
- Previously emitted AnimalOwner with no subscriptions on this contact method

**Input:** SubscriptionGroup INSERT — id=5, name="Newsletter", active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] includes subscriptions[] with name="Newsletter"

---

### 7.3 SubscriptionGroup Update — Relevant Field (name)

**Scenario:** A SubscriptionGroup's name is updated — cascades through EPSG → EmailPhone → Contact.

**Preconditions:**
- SubscriptionGroup(id=1, name="Marketing", active=1) exists
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with subscription name="Marketing"

**Input:** SubscriptionGroup UPDATE — id=1, name="Promotions"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] subscription name changed to "Promotions"

---

### 7.4 SubscriptionGroup Update — Relevant Field (active 1→0)

**Scenario:** A SubscriptionGroup is deactivated — the subscription is excluded from output.

**Preconditions:**
- SubscriptionGroup(id=1, name="Marketing", active=1) exists
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with subscription name="Marketing"

**Input:** SubscriptionGroup UPDATE — id=1, active=0

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] no longer contains the "Marketing" subscription (excluded because SubscriptionGroup.active=0)

---

## 8. Address Changes

### 8.1 Address Insert — No Referencing Contacts

**Scenario:** A new Address is inserted but no Contact references it.

**Preconditions:**
- No Contact has address_physical_id=10 or address_postal_id=10

**Input:** Address INSERT — id=10, street1="999 Nowhere St", active=1

**Expected Output:**
- **0 messages** — no Contact references this Address

---

### 8.2 Address Insert — With Pre-Existing Contact Reference

**Scenario:** An Address arrives late and a Contact already references it.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", address_physical_id=5) exists with ≥1 Animal
- Previously emitted with no physical address (Address not yet in store)
- No Address with id=5 exists

**Input:** Address INSERT — id=5, street1="42 Oak Ave", city="Melbourne", state="VIC", postal_code="3000", country_id=1, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] now contains address with type=ADDRESS_TYPE_PHYSICAL, line_1="42 Oak Ave", city="Melbourne"

---

### 8.3 Address Update — Relevant Field (street1)

**Scenario:** An Address's street1 is updated — referencing Contacts are re-emitted.

**Preconditions:**
- Address(id=1, street1="10 Old St") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted with line_1="10 Old St"

**Input:** Address UPDATE — id=1, street1="20 New Rd"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] physical address now has line_1="20 New Rd"

---

### 8.4 Address Update — Irrelevant Field (uid)

**Scenario:** An Address's uid is updated — not mapped to output.

**Preconditions:**
- Address(id=1, uid="addr-uid-old") exists
- Contact(id=1, address_physical_id=1) exists with ≥1 Animal, previously emitted

**Input:** Address UPDATE — id=1, uid="addr-uid-new"

**Expected Output:**
- **0 messages** — Address.uid is not mapped to output. OutputReducer deduplication suppresses.

---

### 8.5 Address Used as Both Physical and Postal

**Scenario:** The same Address is referenced as both physical and postal by a Contact.

**Preconditions:**
- Address(id=1, street1="100 Main St", city="Sydney", active=1, country_id=1) exists
- Country(id=1, isoname="AUS") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1, address_postal_id=1) exists with ≥1 Animal

**Input:** Address UPDATE — id=1, street1="101 Main St"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] contains two entries for the same address: one with type=ADDRESS_TYPE_PHYSICAL and one with type=ADDRESS_TYPE_POSTAL, both with line_1="101 Main St"

---

## 9. EmailPhone Changes

### 9.1 EmailPhone Insert — New Contact Method

**Scenario:** A new EmailPhone is inserted for a Contact — the Contact output gains a new contact method.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- EmailPhoneType(id=1, name="Email") exists
- Previously emitted AnimalOwner with no contact methods

**Input:** EmailPhone INSERT — id=1, contact_id=1, type_id=1, name="Work Email", content="alice@work.com", preferred=1, active=1, updated_at=1700000000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now contains: name="Work Email", content="alice@work.com", type=CONTACT_METHOD_TYPE_EMAIL, preferred=true, status=STATUS_ACTIVE

---

### 9.2 EmailPhone Update — Relevant Field (content)

**Scenario:** An EmailPhone's content is updated.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, content="old@work.com") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with content="old@work.com"

**Input:** EmailPhone UPDATE — id=1, content="new@work.com", updated_at=1700006000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now has content="new@work.com"

---

### 9.3 EmailPhone Update — Relevant Field (preferred)

**Scenario:** An EmailPhone's preferred flag changes from 0 to 1.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, preferred=0) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with preferred=false

**Input:** EmailPhone UPDATE — id=1, preferred=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now has preferred=true (preferred == 1 → true)

---

### 9.4 EmailPhone Update — Irrelevant Field (internal id change scenario)

**Scenario:** A non-mapped field on EmailPhone is changed — no output change.

**Preconditions:**
- EmailPhone(id=1, contact_id=1) exists with all relevant fields unchanged
- Contact(id=1) exists with ≥1 Animal, previously emitted

**Input:** EmailPhone UPDATE — id=1, only internal fields changed (e.g., a non-mapped metadata field), updated_at unchanged

**Expected Output:**
- **0 messages** — no relevant field changed. OutputReducer deduplication suppresses.

---

### 9.5 EmailPhone Preferred Value Not Equal to 1

**Scenario:** An EmailPhone has preferred=2 (not 1) — preferred maps to false (only == 1 → true).

**Preconditions:**
- EmailPhone(id=1, contact_id=1, preferred=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with preferred=true

**Input:** EmailPhone UPDATE — id=1, preferred=2

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now has preferred=false (preferred == 1 → true; 2 ≠ 1 → false)

---

## 10. EmailPhoneSubscriptionGroup Junction Changes

### 10.1 EPSG Insert — Add Subscription to EmailPhone

**Scenario:** A new junction record links an EmailPhone to a SubscriptionGroup — the subscription appears in output.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- SubscriptionGroup(id=1, name="Newsletter", active=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with no subscriptions on this contact method

**Input:** EmailPhoneSubscriptionGroup INSERT — id=1, email_phone_id=1, subscription_group_id=1, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] for EmailPhone(id=1) now has subscriptions[] containing name="Newsletter"

---

### 10.2 EPSG Insert — Active=0 (Excluded)

**Scenario:** A junction record is inserted with active=0 — the subscription link is excluded from output.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- SubscriptionGroup(id=2, name="Promos", active=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted

**Input:** EmailPhoneSubscriptionGroup INSERT — id=2, email_phone_id=1, subscription_group_id=2, active=0

**Expected Output:**
- **0 messages** — EPSG with active=0 is excluded from output. The assembled AnimalOwner is unchanged; OutputReducer deduplication suppresses.

---

### 10.3 EPSG Update — Active 1→0 (Remove Subscription from Output)

**Scenario:** An existing active junction record is deactivated — the subscription is removed from output.

**Preconditions:**
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- SubscriptionGroup(id=1, name="Newsletter", active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with subscription "Newsletter"

**Input:** EmailPhoneSubscriptionGroup UPDATE — id=1, active=0

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] for EmailPhone(id=1) no longer has "Newsletter" in subscriptions[]

---

### 10.4 EPSG Update — Active 0→1 (Restore Subscription to Output)

**Scenario:** A previously inactive junction record is reactivated — the subscription reappears in output.

**Preconditions:**
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=0) exists
- SubscriptionGroup(id=1, name="Newsletter", active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted without subscription "Newsletter"

**Input:** EmailPhoneSubscriptionGroup UPDATE — id=1, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] for EmailPhone(id=1) now includes "Newsletter" in subscriptions[]

---

### 10.5 EPSG Delete (Tombstone)

**Scenario:** A junction record is deleted — non-root tombstone, does NOT trigger re-emission.

**Preconditions:**
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- Previously emitted with subscription

**Input:** EmailPhoneSubscriptionGroup DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — non-root entity tombstones only invalidate the local index and do NOT trigger re-emission

---

## 11. Foreign Key Update Scenarios

### 11.1 Contact FK Change — hospital_id

**Scenario:** A Contact changes its hospital_id to a different Hospital.

**Preconditions:**
- Hospital(id=1, uid="hosp-uid-1", sap_id="SAP001") exists
- Hospital(id=2, uid="hosp-uid-2", sap_id="SAP002") exists
- Contact(id=1, uid="contact-uid-1", hospital_id=1) exists with ≥1 Animal
- Previously emitted with primary_hospital_id="hosp-uid-1"

**Input:** Contact UPDATE — id=1, hospital_id=2, updated_at=1700007000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with primary_hospital_id="hosp-uid-2", source.sap_id="SAP002"

---

### 11.2 Contact FK Change — address_physical_id

**Scenario:** A Contact changes its physical address reference.

**Preconditions:**
- Address(id=1, street1="10 Old St") exists
- Address(id=2, street1="20 New Ave") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted with physical address line_1="10 Old St"

**Input:** Contact UPDATE — id=1, address_physical_id=2, updated_at=1700008000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] physical address now has line_1="20 New Ave"

---

### 11.3 Contact FK Change — address_postal_id

**Scenario:** A Contact changes its postal address reference.

**Preconditions:**
- Address(id=3, street1="PO Box 100") exists
- Address(id=4, street1="PO Box 200") exists
- Contact(id=1, uid="contact-uid-1", address_postal_id=3) exists with ≥1 Animal
- Previously emitted with postal address line_1="PO Box 100"

**Input:** Contact UPDATE — id=1, address_postal_id=4, updated_at=1700009000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] postal address now has line_1="PO Box 200"

---

### 11.4 Contact FK Change — title_id

**Scenario:** A Contact changes its title reference.

**Preconditions:**
- ContactTitle(id=1, name="Mr.") exists
- ContactTitle(id=2, name="Dr.") exists
- Contact(id=1, uid="contact-uid-1", title_id=1) exists with ≥1 Animal
- Previously emitted with title="Mr."

**Input:** Contact UPDATE — id=1, title_id=2, updated_at=1700010000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with title="Dr."

---

### 11.5 Address FK Change — country_id

**Scenario:** An Address changes its country_id to a different Country.

**Preconditions:**
- Country(id=1, isoname="AUS") exists
- Country(id=2, isoname="NZL") exists
- Address(id=1, country_id=1) exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted with address country="AUS"

**Input:** Address UPDATE — id=1, country_id=2

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] physical address now has country="NZL"

---

### 11.6 EmailPhone FK Change — type_id

**Scenario:** An EmailPhone changes its type_id to a different EmailPhoneType.

**Preconditions:**
- EmailPhoneType(id=1, name="Email") exists
- EmailPhoneType(id=2, name="Mobile") exists
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with contact method type=CONTACT_METHOD_TYPE_EMAIL

**Input:** EmailPhone UPDATE — id=1, type_id=2

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now has type=CONTACT_METHOD_TYPE_PHONE, phone_type=PHONE_TYPE_MOBILE

---

## 12. Cascading Propagation Scenarios

### 12.1 Country → Address → Contact (Multi-Hop)

**Scenario:** A Country update propagates through Address to Contact — two-hop chain.

**Preconditions:**
- Country(id=1, isoname="AUS") exists
- Address(id=1, country_id=1, street1="5 King St") exists
- Address(id=2, country_id=1, street1="10 Queen St") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Contact(id=2, uid="contact-uid-2", address_postal_id=2) exists with ≥1 Animal

**Input:** Country UPDATE — id=1, isoname="NZL"

**Expected Output:**
- **2 messages** on sink topic (fan-out through 2 Addresses to 2 Contacts)
- Key "contact-uid-1": address country="NZL"
- Key "contact-uid-2": address country="NZL"

---

### 12.2 EmailPhoneType → EmailPhone → Contact (Multi-Hop)

**Scenario:** An EmailPhoneType update propagates through EmailPhone to Contact — two-hop chain.

**Preconditions:**
- EmailPhoneType(id=1, name="Mobile") exists
- EmailPhone(id=1, type_id=1, contact_id=1) exists
- EmailPhone(id=2, type_id=1, contact_id=2) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Contact(id=2, uid="contact-uid-2") exists with ≥1 Animal

**Input:** EmailPhoneType UPDATE — id=1, name="Landline"

**Expected Output:**
- **2 messages** on sink topic (fan-out through 2 EmailPhones to 2 Contacts)
- Key "contact-uid-1": contact method phone_type=PHONE_TYPE_LANDLINE
- Key "contact-uid-2": contact method phone_type=PHONE_TYPE_LANDLINE

---

### 12.3 SubscriptionGroup → EPSG → EmailPhone → Contact (Three-Hop)

**Scenario:** A SubscriptionGroup name update propagates through the full three-hop chain.

**Preconditions:**
- SubscriptionGroup(id=1, name="Marketing", active=1) exists
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** SubscriptionGroup UPDATE — id=1, name="Digital Marketing"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] subscription name="Digital Marketing"

---

### 12.4 Large Fan-Out — Hospital Referenced by Many Contacts

**Scenario:** A Hospital update triggers re-emission for all 3 Contacts that reference it.

**Preconditions:**
- Hospital(id=1, uid="hosp-uid-1", sap_id="SAP001") exists
- Contact(id=1, uid="c-uid-1", hospital_id=1), Contact(id=2, uid="c-uid-2", hospital_id=1), Contact(id=3, uid="c-uid-3", hospital_id=1) — all exist with ≥1 Animal each

**Input:** Hospital UPDATE — id=1, sap_id="SAP999"

**Expected Output:**
- **3 messages** on sink topic (one per Contact)
- Keys: "c-uid-1", "c-uid-2", "c-uid-3" — all with source.sap_id="SAP999"

---

### 12.5 SubscriptionGroup Fan-Out — Multiple EmailPhones via Multiple Junction Records

**Scenario:** A SubscriptionGroup is linked to multiple EmailPhones via separate junction records — update fans out to all.

**Preconditions:**
- SubscriptionGroup(id=1, name="Alerts", active=1) exists
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhoneSubscriptionGroup(id=2, email_phone_id=2, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1, type_id=1) and EmailPhone(id=2, contact_id=2, type_id=1) exist
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="c-uid-1") and Contact(id=2, uid="c-uid-2") exist, each with ≥1 Animal

**Input:** SubscriptionGroup UPDATE — id=1, name="Urgent Alerts"

**Expected Output:**
- **2 messages** on sink topic
- Key "c-uid-1": subscription name="Urgent Alerts"
- Key "c-uid-2": subscription name="Urgent Alerts"

---

## 13. Null/Missing FK Scenarios

### 13.1 Contact Insert with Null title_id

**Scenario:** A Contact is inserted with no title — the output has an empty/default title field.

**Preconditions:**
- Animal(id=1, contact_id=1) exists
- Hospital(id=1, uid="hosp-uid-1") exists

**Input:** Contact INSERT — id=1, uid="contact-uid-1", title_id=null, hospital_id=1, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with title="" (empty/default, no FK lookup performed)

---

### 13.2 Contact Insert with Null address_physical_id and address_postal_id

**Scenario:** A Contact has no addresses — output has empty addresses array.

**Preconditions:**
- Animal(id=1, contact_id=1) exists
- Hospital(id=1) exists

**Input:** Contact INSERT — id=1, uid="contact-uid-1", address_physical_id=null, address_postal_id=null, hospital_id=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with addresses[] empty

---

### 13.3 Address Insert with Null country_id

**Scenario:** An Address has a nullable country_id set to null — output address has empty country.

**Preconditions:**
- Address(id=1, country_id=null, street1="5 Local St") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal
- Previously emitted

**Input:** Address UPDATE — id=1, street1="6 Local St" (triggers re-assembly)

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] has address with country="" (null FK, no Country lookup)

---

### 13.4 Contact with Non-Null hospital_id but Hospital Not in Store (FK Dependency Gate)

**Scenario:** A Contact references a Hospital that hasn't arrived yet — assembler returns ready=false.

**Preconditions:**
- Animal(id=1, contact_id=1) exists
- No Hospital with id=99 in store

**Input:** Contact INSERT — id=1, uid="contact-uid-1", hospital_id=99, active=1

**Expected Output:**
- **0 messages** — FK dependency gate: Contact references Hospital(id=99) which is not in store. Assembler returns ready=false.

---

### 13.5 Contact with Null hospital_id (No FK Dependency Gate)

**Scenario:** A Contact has null hospital_id — no FK gate, assembler proceeds with empty hospital fields.

**Preconditions:**
- Animal(id=1, contact_id=1) exists

**Input:** Contact INSERT — id=1, uid="contact-uid-1", hospital_id=null, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with primary_hospital_id="" (empty), source.sap_id="" (empty)

---

## 14. Delete/Tombstone Scenarios

### 14.1 Contact Tombstone

**Scenario:** A Contact is deleted — tombstone produced on output topic.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted as AnimalOwner

**Input:** Contact DELETE (tombstone) — id=1

**Expected Output:**
- **1 tombstone** on sink topic
- Key: "contact-uid-1", value: null

---

### 14.2 Animal Tombstone — Last Animal (Triggers AnimalOwner Tombstone)

**Scenario:** The last Animal for a Contact is deleted — AnimalOwner tombstone sent.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists
- Animal(id=1, contact_id=1) is the only Animal for Contact id=1

**Input:** Animal DELETE (tombstone) — id=1

**Expected Output:**
- **1 tombstone** on sink topic
- Key: "contact-uid-1", value: null

---

### 14.3 Animal Tombstone — Not Last Animal

**Scenario:** One Animal is deleted but the Contact still has other Animals — no output.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists
- Animal(id=1, contact_id=1) and Animal(id=2, contact_id=1) exist

**Input:** Animal DELETE (tombstone) — id=2

**Expected Output:**
- **0 messages** — Contact still has Animal(id=1), remains a valid AnimalOwner. No output change.

---

### 14.4 Hospital Tombstone

**Scenario:** A Hospital is deleted — non-root tombstone, does not trigger re-emission.

**Preconditions:**
- Hospital(id=1) exists, referenced by Contact(id=1)
- Previously emitted

**Input:** Hospital DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — non-root entity tombstone only invalidates the local index

---

### 14.5 Address Tombstone

**Scenario:** An Address is deleted — non-root tombstone, does not trigger re-emission.

**Preconditions:**
- Address(id=1) exists, referenced by Contact(id=1, address_physical_id=1)

**Input:** Address DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — non-root entity tombstone only invalidates the local index

---

### 14.6 EmailPhone Tombstone

**Scenario:** An EmailPhone is deleted — the consumer detects that the old FK (contact_id from persisted record) differs from nil (tombstone has no FK), triggering re-emission to the previously associated Contact.

**Preconditions:**
- EmailPhone(id=1, contact_id=1) exists (previously persisted in store)
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted AnimalOwner with this EmailPhone in contact_method[]

**Input:** EmailPhone DELETE (tombstone) — id=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner re-emitted with contact_method[] no longer containing the deleted EmailPhone

---

### 14.7 ContactTitle Tombstone

**Scenario:** A ContactTitle is deleted — non-root tombstone.

**Preconditions:**
- ContactTitle(id=1) exists, referenced by Contact(id=1, title_id=1)

**Input:** ContactTitle DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — non-root entity tombstone only invalidates the local index

---

### 14.8 Country Tombstone

**Scenario:** A Country is deleted — non-root tombstone.

**Preconditions:**
- Country(id=1) exists, referenced by Address(id=1, country_id=1)

**Input:** Country DELETE (tombstone) — id=1

**Expected Output:**
- **0 messages** — non-root entity tombstone only invalidates the local index

---

## 15. Out-of-Order Message Scenarios

### 15.1 Contact Before Hospital (FK Gate Then Hospital Arrives)

**Scenario:** Contact arrives before Hospital — FK dependency gate blocks emission. Hospital arrival then triggers emission.

**Preconditions:**
- Animal(id=1, contact_id=1) exists
- No Hospital with id=1 exists

**Step 1 Input:** Contact INSERT — id=1, uid="contact-uid-1", hospital_id=1, active=1

**Step 1 Expected Output:**
- **0 messages** — Hospital(id=1) not in store. FK dependency gate: assembler returns ready=false.

**Step 2 Input:** Hospital INSERT — id=1, uid="hosp-uid-1", sap_id="SAP001"

**Step 2 Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- Full AnimalOwner with primary_hospital_id="hosp-uid-1", source.sap_id="SAP001"

---

### 15.2 EmailPhone Before EmailPhoneType

**Scenario:** EmailPhone arrives before its type — Contact assembly fails due to unknown type. Type arrival resolves it.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", hospital_id=1) exists with ≥1 Animal, Hospital(id=1) exists
- No EmailPhoneType with id=1 exists

**Step 1 Input:** EmailPhone INSERT — id=1, contact_id=1, type_id=1, name="Phone", content="555-0100"

**Step 1 Expected Output:**
- **0 messages** — EmailPhoneType(id=1) not in store. Assembly fails for the Contact method, assembly skipped.

**Step 2 Input:** EmailPhoneType INSERT — id=1, name="Mobile"

**Step 2 Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with contact_method[] containing type=CONTACT_METHOD_TYPE_PHONE, phone_type=PHONE_TYPE_MOBILE

---

### 15.3 EPSG Before SubscriptionGroup

**Scenario:** A junction record arrives before the SubscriptionGroup — the SubscriptionGroup lookup fails, causing the Contact assembly to be skipped. When the SubscriptionGroup later arrives, assembly succeeds.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- No SubscriptionGroup with id=5 exists

**Step 1 Input:** EmailPhoneSubscriptionGroup INSERT — id=1, email_phone_id=1, subscription_group_id=5, active=1

**Step 1 Expected Output:**
- **0 messages** — SubscriptionGroup(id=5) not in store. The lookup failure causes the Contact assembly to be skipped entirely (missing dependency handling: assembly returns nil).

**Step 2 Input:** SubscriptionGroup INSERT — id=5, name="Newsletter", active=1

**Step 2 Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now includes subscriptions[] with name="Newsletter"

---

### 15.4 Animal Before Contact

**Scenario:** Animal arrives before the Contact it references — no output until Contact arrives.

**Preconditions:**
- Hospital(id=1) exists
- No Contact with id=5 exists

**Step 1 Input:** Animal INSERT — id=1, contact_id=5

**Step 1 Expected Output:**
- **0 messages** — Contact(id=5) not in store, nothing to assemble

**Step 2 Input:** Contact INSERT — id=5, uid="contact-uid-5", hospital_id=1, active=1

**Step 2 Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-5"
- Full AnimalOwner assembled

---

### 15.5 Complete Reverse Order (All Dependencies Before Root)

**Scenario:** All entities arrive in reverse dependency order — output only produced when Contact (root) arrives last.

**Preconditions:**
- Nothing in store

**Input sequence:**
1. Country INSERT — id=1, isoname="AUS" → **0 messages**
2. Address INSERT — id=1, country_id=1, street1="1 Test Rd" → **0 messages**
3. Hospital INSERT — id=1, uid="hosp-uid-1", sap_id="SAP001" → **0 messages**
4. ContactTitle INSERT — id=1, name="Ms." → **0 messages**
5. EmailPhoneType INSERT — id=1, name="Email" → **0 messages**
6. SubscriptionGroup INSERT — id=1, name="Updates", active=1 → **0 messages**
7. Animal INSERT — id=1, contact_id=1 → **0 messages** (Contact not yet in store)
8. Contact INSERT — id=1, uid="contact-uid-1", hospital_id=1, title_id=1, address_physical_id=1, active=1 → **1 message**

**Expected Final Output:**
- **1 message** on sink topic (only from step 8)
- Key: "contact-uid-1"
- Full AnimalOwner with title="Ms.", primary_hospital_id="hosp-uid-1", address country="AUS", source.sap_id="SAP001"

---

## 16. Multiple Entity Relationship Scenarios

### 16.1 Multiple Contacts Share Same Hospital (Fan-Out)

**Scenario:** 3 Contacts reference the same Hospital — Hospital update triggers 3 outputs.

**Preconditions:**
- Hospital(id=1, uid="hosp-uid-1", sap_id="SAP001") exists
- Contact(id=1, uid="c-uid-1", hospital_id=1), Contact(id=2, uid="c-uid-2", hospital_id=1), Contact(id=3, uid="c-uid-3", hospital_id=1) — all with ≥1 Animal

**Input:** Hospital UPDATE — id=1, uid="hosp-uid-1-new"

**Expected Output:**
- **3 messages** on sink topic
- Keys: "c-uid-1", "c-uid-2", "c-uid-3" — all with primary_hospital_id="hosp-uid-1-new"

---

### 16.2 Multiple EmailPhones Share Same EmailPhoneType (Fan-Out)

**Scenario:** 2 EmailPhones on different Contacts reference the same type — type update triggers 2 outputs.

**Preconditions:**
- EmailPhoneType(id=1, name="Mobile") exists
- EmailPhone(id=1, type_id=1, contact_id=1) and EmailPhone(id=2, type_id=1, contact_id=2) exist
- Contact(id=1, uid="c-uid-1") and Contact(id=2, uid="c-uid-2") — both with ≥1 Animal

**Input:** EmailPhoneType UPDATE — id=1, name="Landline"

**Expected Output:**
- **2 messages** on sink topic
- Key "c-uid-1" and "c-uid-2": contact methods now have phone_type=PHONE_TYPE_LANDLINE

---

### 16.3 Multiple Contacts Share Same Address (Physical)

**Scenario:** 2 Contacts reference the same physical Address — Address update triggers 2 outputs.

**Preconditions:**
- Address(id=1, street1="10 Shared St") exists
- Contact(id=1, uid="c-uid-1", address_physical_id=1) and Contact(id=2, uid="c-uid-2", address_physical_id=1) — both with ≥1 Animal

**Input:** Address UPDATE — id=1, street1="10 Updated St"

**Expected Output:**
- **2 messages** on sink topic
- Keys "c-uid-1" and "c-uid-2": addresses[] physical address line_1="10 Updated St"

---

### 16.4 Contact with Multiple EmailPhones

**Scenario:** A Contact has 3 EmailPhones — all appear in contact_method[] output.

**Preconditions:**
- EmailPhoneType(id=1, name="Email"), EmailPhoneType(id=2, name="Mobile"), EmailPhoneType(id=3, name="Landline") exist
- EmailPhone(id=1, contact_id=1, type_id=1, content="a@b.com"), EmailPhone(id=2, contact_id=1, type_id=2, content="555-0100"), EmailPhone(id=3, contact_id=1, type_id=3, content="555-0200") exist
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** Contact UPDATE — id=1, last_name="Updated", updated_at=1700011000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] contains 3 entries: Email, Mobile, and Landline types

---

## 17. Many-to-Many Relationship Scenarios

### 17.1 EmailPhone with Zero Subscriptions

**Scenario:** An EmailPhone has no junction records — no subscriptions in output.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists, no EPSG records for email_phone_id=1
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhone UPDATE — id=1, name="Primary Email", updated_at=1700012000

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] for this EmailPhone has subscriptions[] empty

---

### 17.2 EmailPhone with One Subscription

**Scenario:** An EmailPhone has exactly one active junction record.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- SubscriptionGroup(id=1, name="Newsletter", active=1) exists
- EmailPhoneSubscriptionGroup(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhone UPDATE — id=1, content="updated@email.com"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] has subscriptions[] containing exactly 1 entry: name="Newsletter"

---

### 17.3 EmailPhone with Many Subscriptions

**Scenario:** An EmailPhone has 3 active subscriptions.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- SubscriptionGroup(id=1, name="News", active=1), SubscriptionGroup(id=2, name="Promos", active=1), SubscriptionGroup(id=3, name="Alerts", active=1) exist
- EPSG(id=1, ep_id=1, sg_id=1, active=1), EPSG(id=2, ep_id=1, sg_id=2, active=1), EPSG(id=3, ep_id=1, sg_id=3, active=1) exist
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhone UPDATE — id=1, name="Main Email"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] has subscriptions[] containing 3 entries: "News", "Promos", "Alerts"

---

### 17.4 Add and Remove Subscription Cycle

**Scenario:** A subscription is added, then removed (via EPSG active toggle) — output reflects each change.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- SubscriptionGroup(id=1, name="Digest", active=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- No EPSG linking them

**Step 1 Input:** EPSG INSERT — id=1, email_phone_id=1, subscription_group_id=1, active=1

**Step 1 Expected Output:**
- **1 message** — subscriptions[] now contains "Digest"

**Step 2 Input:** EPSG UPDATE — id=1, active=0

**Step 2 Expected Output:**
- **1 message** — subscriptions[] no longer contains "Digest"

**Step 3 Input:** EPSG UPDATE — id=1, active=1

**Step 3 Expected Output:**
- **1 message** — subscriptions[] contains "Digest" again

---

## 18. Complex Real-World Scenarios

### 18.1 New Client Onboarding

**Scenario:** A new client is fully set up: Hospital, Contact, Animal, Address, EmailPhone with subscriptions — all arrive in natural order.

**Preconditions:**
- Empty store

**Input sequence:**
1. Hospital INSERT — id=1, uid="hosp-uid-1", sap_id="SAP001" → **0 messages**
2. ContactTitle INSERT — id=1, name="Mr." → **0 messages**
3. Country INSERT — id=1, isoname="AUS" → **0 messages**
4. Address INSERT — id=1, country_id=1, street1="42 Wallaby Way", city="Sydney", active=1 → **0 messages**
5. EmailPhoneType INSERT — id=1, name="Email" → **0 messages**
6. EmailPhoneType INSERT — id=2, name="Mobile" → **0 messages**
7. Contact INSERT — id=1, uid="contact-uid-1", hospital_id=1, title_id=1, address_physical_id=1, first_name="John", last_name="Doe", active=1 → **0 messages** (no Animal yet)
8. Animal INSERT — id=1, contact_id=1 → **1 message** (Contact now qualifies as AnimalOwner)
9. EmailPhone INSERT — id=1, contact_id=1, type_id=1, name="Primary", content="john@example.com", preferred=1, active=1 → **1 message**
10. EmailPhone INSERT — id=2, contact_id=1, type_id=2, name="Cell", content="555-0100", preferred=0, active=1 → **1 message**
11. SubscriptionGroup INSERT — id=1, name="Newsletter", active=1 → **0 messages** (no EPSG yet)
12. EPSG INSERT — id=1, email_phone_id=1, subscription_group_id=1, active=1 → **1 message**

**Expected Final Output (message 12):**
- Key: "contact-uid-1"
- AnimalOwner: id="contact-uid-1", status=STATUS_ACTIVE, first_name="John", last_name="Doe", title="Mr.", primary_hospital_id="hosp-uid-1", source.sap_id="SAP001", source.pims=PIMS_EZYVET
- addresses[]: 1 entry — type=ADDRESS_TYPE_PHYSICAL, line_1="42 Wallaby Way", city="Sydney", country="AUS"
- contact_method[]: 2 entries — Email preferred=true with subscriptions=["Newsletter"], Mobile preferred=false

---

### 18.2 Client Data Correction

**Scenario:** A client's personal details, address, and contact method are corrected in a batch of updates.

**Preconditions:**
- Fully set up Contact(id=1, uid="contact-uid-1", first_name="Jon", last_name="Doe") with all dependencies, ≥1 Animal
- Address(id=1, street1="42 Wlaby Way") — typo
- EmailPhone(id=1, content="jon@exampl.com") — typo

**Input sequence:**
1. Contact UPDATE — id=1, first_name="John" → **1 message** (first_name corrected)
2. Address UPDATE — id=1, street1="42 Wallaby Way" → **1 message** (street corrected)
3. EmailPhone UPDATE — id=1, content="john@example.com" → **1 message** (email corrected)

**Expected:** 3 messages total, each reflecting the progressive corrections.

---

### 18.3 Contact Method Migration (Email → Mobile)

**Scenario:** A client's primary contact method changes from Email to Mobile.

**Preconditions:**
- EmailPhoneType(id=1, name="Email") and EmailPhoneType(id=2, name="Mobile") exist
- EmailPhone(id=1, contact_id=1, type_id=1, preferred=1, active=1) exists
- Contact(id=1, uid="contact-uid-1") with ≥1 Animal

**Input sequence:**
1. EmailPhone INSERT — id=2, contact_id=1, type_id=2, name="New Phone", content="555-0200", preferred=1, active=1 → **1 message** (new mobile added as preferred)
2. EmailPhone UPDATE — id=1, preferred=0 → **1 message** (old email no longer preferred)
3. EmailPhone UPDATE — id=1, active=0 → **1 message** (old email deactivated, status=STATUS_INACTIVE)

**Expected:** 3 messages total. Final state: Mobile is preferred and active, Email is not preferred and STATUS_INACTIVE (still included in output).

---

### 18.4 Full Lifecycle — Create, Update, Deactivate, Reactivate, Delete

**Scenario:** A Contact goes through its entire lifecycle from creation to deletion.

**Preconditions:**
- Hospital(id=1) and all required lookups exist
- Empty Contact store

**Input sequence:**
1. Contact INSERT — id=1, uid="contact-uid-1", hospital_id=1, active=1 → **0 messages** (no Animal)
2. Animal INSERT — id=1, contact_id=1 → **1 message** (first emission)
3. Contact UPDATE — id=1, first_name="Updated" → **1 message** (data change)
4. Contact UPDATE — id=1, active=0 → **1 message** (STATUS_INACTIVE, still emitted)
5. Contact UPDATE — id=1, active=1 → **1 message** (back to STATUS_ACTIVE)
6. Animal DELETE (tombstone) — id=1 → **1 tombstone** (last Animal gone → AnimalOwner tombstone)
7. Animal INSERT — id=2, contact_id=1 → **1 message** (Contact re-qualifies as AnimalOwner)
8. Contact DELETE (tombstone) — id=1 → **1 tombstone** (root deleted)

**Expected:** 4 data messages + 1 tombstone (step 6) + 1 data message (step 7) + 1 tombstone (step 8) = 7 outputs total across the lifecycle.

---

## 19. Irrelevant Field Update Scenarios

### 19.1 Contact — Update Internal ID Field

**Scenario:** A non-mapped internal field on Contact is changed — no output change.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal, previously emitted

**Input:** Contact UPDATE — id=1, only internal metadata changed, all relevant fields (uid, active, first_name, last_name, date_of_birth, notes, code, created_at, updated_at) unchanged

**Expected Output:**
- **0 messages** — OutputReducer deduplication: assembled output identical to previously published

---

### 19.2 Hospital — Update Active Flag

**Scenario:** Hospital active flag changed — not mapped to output.

**Preconditions:**
- Hospital(id=1, active=1) exists
- Contact(id=1, hospital_id=1) exists with ≥1 Animal, previously emitted
- Contact.updated_at is already larger than Hospital.updated_at

**Input:** Hospital UPDATE — id=1, active=0 (updated_at remains below Contact.updated_at)

**Expected Output:**
- **0 messages** — Hospital.active is not mapped to output

---

### 19.3 ContactTitle — Update Active Flag

**Scenario:** ContactTitle active flag changed — not mapped to output.

**Preconditions:**
- ContactTitle(id=1, active=1) exists
- Contact(id=1, title_id=1) exists with ≥1 Animal, previously emitted

**Input:** ContactTitle UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — ContactTitle.active is not mapped to output

---

### 19.4 Address — Update UID

**Scenario:** Address.uid changed — not mapped to output.

**Preconditions:**
- Address(id=1, uid="old-uid") exists
- Contact(id=1, address_physical_id=1) with ≥1 Animal, previously emitted

**Input:** Address UPDATE — id=1, uid="new-uid"

**Expected Output:**
- **0 messages** — Address.uid is not mapped to output

---

### 19.5 Country — Update Active Flag

**Scenario:** Country active flag changed — not mapped to output.

**Preconditions:**
- Country(id=1, active=1) exists
- Address(id=1, country_id=1) exists
- Contact(id=1, address_physical_id=1) with ≥1 Animal, previously emitted

**Input:** Country UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — Country.active is not mapped to output

---

### 19.6 EmailPhoneType — Update Active Flag

**Scenario:** EmailPhoneType active flag changed — not mapped to output.

**Preconditions:**
- EmailPhoneType(id=1, active=1) exists
- EmailPhone(id=1, type_id=1, contact_id=1) exists
- Contact(id=1) with ≥1 Animal, previously emitted

**Input:** EmailPhoneType UPDATE — id=1, active=0

**Expected Output:**
- **0 messages** — EmailPhoneType.active is not mapped to output

---

### 19.7 Non-Contact Entity updated_at Below Current Max

**Scenario:** A non-Contact entity's updated_at increases but remains below the current modified_at max — no output change.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1", updated_at=1700010000) exists with ≥1 Animal
- Hospital(id=1, updated_at=1700005000) exists
- Current modified_at = max(1700010000, 1700005000) = 1700010000
- Previously emitted with modified_at=1700010000

**Input:** Hospital UPDATE — id=1, updated_at=1700008000 (still below 1700010000), no relevant field changed

**Expected Output:**
- **0 messages** — Hospital.updated_at increased but is still below Contact.updated_at. modified_at remains 1700010000. OutputReducer deduplication suppresses.

---

## 20. Active Flag Filtering Scenarios

### 20.1 Contact Active=0 (Included with STATUS_INACTIVE)

**Scenario:** A Contact with active=0 is emitted — NOT excluded, included with STATUS_INACTIVE.

**Preconditions:**
- Animal(id=1, contact_id=1) exists
- Hospital(id=1) exists

**Input:** Contact INSERT — id=1, uid="contact-uid-1", active=0, hospital_id=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner with status=STATUS_INACTIVE (included, not filtered)

---

### 20.2 Address Active=0 (Included with STATUS_INACTIVE)

**Scenario:** An Address with active=0 appears in output with STATUS_INACTIVE.

**Preconditions:**
- Address(id=1, active=0, street1="123 Old St") exists
- Contact(id=1, uid="contact-uid-1", address_physical_id=1) exists with ≥1 Animal

**Input:** Contact UPDATE — id=1, first_name="Trigger" (triggers re-assembly)

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner addresses[] includes address with status=STATUS_INACTIVE, line_1="123 Old St"

---

### 20.3 EmailPhone Active=0 (Included with STATUS_INACTIVE)

**Scenario:** An EmailPhone with active=0 appears in output with STATUS_INACTIVE.

**Preconditions:**
- EmailPhoneType(id=1, name="Email") exists
- EmailPhone(id=1, contact_id=1, type_id=1, active=0, content="old@email.com") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhone UPDATE — id=1, content="updated@email.com"

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] includes contact method with status=STATUS_INACTIVE, content="updated@email.com"

---

### 20.4 EmailPhoneSubscriptionGroup Active=0 Insert (Excluded from Output)

**Scenario:** A junction record with active=0 is inserted — the subscription is excluded from output.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- SubscriptionGroup(id=1, name="Spam", active=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhoneSubscriptionGroup INSERT — id=1, email_phone_id=1, subscription_group_id=1, active=0

**Expected Output:**
- **0 messages** — EPSG with active=0 means subscription is excluded from output. Assembled output unchanged; OutputReducer deduplication suppresses.

---

### 20.5 EmailPhoneSubscriptionGroup Active 1→0 (Subscription Removed from Output)

**Scenario:** An active junction record is deactivated — the subscription disappears from output.

**Preconditions:**
- EPSG(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- SubscriptionGroup(id=1, name="Updates", active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted with subscription "Updates"

**Input:** EmailPhoneSubscriptionGroup UPDATE — id=1, active=0

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] no longer contains "Updates" subscription

---

### 20.6 SubscriptionGroup Active=0 (Subscription Excluded from Output)

**Scenario:** A SubscriptionGroup with active=0 is excluded from output even if EPSG is active.

**Preconditions:**
- SubscriptionGroup(id=1, name="Old Group", active=0) exists
- EPSG(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted without this subscription (because SG was already inactive)

**Input:** SubscriptionGroup UPDATE — id=1, name="Renamed Old Group" (still active=0)

**Expected Output:**
- **0 messages** — SubscriptionGroup with active=0 is excluded from output. Name change on inactive SG doesn't affect output. OutputReducer deduplication suppresses.

---

### 20.7 SubscriptionGroup Active 0→1 (Subscription Appears in Output)

**Scenario:** A previously inactive SubscriptionGroup is reactivated — its subscriptions appear in output.

**Preconditions:**
- SubscriptionGroup(id=1, name="Reactivated Group", active=0) exists
- EPSG(id=1, email_phone_id=1, subscription_group_id=1, active=1) exists
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- EmailPhoneType(id=1, name="Email") exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- Previously emitted without this subscription

**Input:** SubscriptionGroup UPDATE — id=1, active=1

**Expected Output:**
- **1 message** on sink topic
- Key: "contact-uid-1"
- AnimalOwner contact_method[] now includes subscriptions[] with name="Reactivated Group"

---

## Appendix: Data Quality Limit Scenarios

### A.1 Exceed 500 Contact Methods per Contact

**Scenario:** A Contact has more than 500 EmailPhones — the Contact is not emitted.

**Preconditions:**
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal
- 500 EmailPhone records exist for contact_id=1 (all valid with proper types)
- Previously emitted AnimalOwner with 500 contact methods

**Input:** EmailPhone INSERT — id=501, contact_id=1, type_id=1, name="Overflow", content="overflow@email.com", active=1

**Expected Output:**
- **0 messages** — Contact has 501 contact methods, exceeding the 500 limit. Contact is not emitted and a warning is logged. (Note: the previously published output remains until a re-assembly produces output again.)

---

### A.2 Exceed 200 Subscription Groups per EmailPhone

**Scenario:** An EmailPhone has more than 200 subscription groups — the EmailPhone assembly returns nil.

**Preconditions:**
- EmailPhone(id=1, contact_id=1, type_id=1) exists
- 200 active EPSG records exist for email_phone_id=1
- 200 active SubscriptionGroups referenced

**Input:** EmailPhoneSubscriptionGroup INSERT — id=201, email_phone_id=1, subscription_group_id=201, active=1 (with SubscriptionGroup id=201 existing)

**Expected Output:**
- **0 messages** — EmailPhone(id=1) has 201 subscription groups, exceeding the 200 limit. EmailPhone assembly returns nil. Contact assembly may fail or emit without this EmailPhone.

---

### A.3 Unknown EmailPhoneType Name

**Scenario:** An EmailPhoneType has an unrecognized name — Contact assembly fails with error.

**Preconditions:**
- EmailPhoneType(id=5, name="Pager") exists (not "Email", "Fax", "Mobile", or "Landline")
- EmailPhone(id=1, contact_id=1, type_id=5) exists
- Contact(id=1, uid="contact-uid-1") exists with ≥1 Animal

**Input:** EmailPhone UPDATE — id=1, name="Office Pager" (triggers re-assembly)

**Expected Output:**
- **0 messages** — Unknown EmailPhoneType.name "Pager" causes an error. Contact assembly fails. Contact is not emitted.

---

## Summary (Bottom)

### Coverage Overview

| # | Category | Test Count |
|---|----------|------------|
| 1 | Contact Direct Changes | 6 |
| 2 | Animal (Gating Entity) Changes | 5 |
| 3 | Hospital Changes | 4 |
| 4 | ContactTitle Changes | 4 |
| 5 | Country Changes | 4 |
| 6 | EmailPhoneType Changes | 4 |
| 7 | SubscriptionGroup Changes | 4 |
| 8 | Address Changes | 5 |
| 9 | EmailPhone Changes | 5 |
| 10 | EmailPhoneSubscriptionGroup Junction Changes | 5 |
| 11 | Foreign Key Update Scenarios | 6 |
| 12 | Cascading Propagation Scenarios | 5 |
| 13 | Null/Missing FK Scenarios | 5 |
| 14 | Delete/Tombstone Scenarios | 8 |
| 15 | Out-of-Order Message Scenarios | 5 |
| 16 | Multiple Entity Relationship Scenarios | 4 |
| 17 | Many-to-Many Relationship Scenarios | 4 |
| 18 | Complex Real-World Scenarios | 4 |
| 19 | Irrelevant Field Update Scenarios | 7 |
| 20 | Active Flag Filtering Scenarios | 7 |
| A | Data Quality Limit Scenarios | 3 |
| | **Total** | **102** |

### Trigger × Outcome Matrix

| Entity | Insert → outputs | Update (relevant) → outputs | Update (irrelevant) → outputs | Delete/Tombstone → outputs |
|--------|-----------------|----------------------------|-------------------------------|---------------------------|
| Contact (root) | 1 (if ≥1 Animal exists) | 1 | 0 | 1 tombstone |
| Animal (gate) | 1 (triggers Contact emission) | N/A | N/A | 0 (not last) or 1 tombstone (last) |
| Hospital | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| ContactTitle | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| Address | 0 (no refs) or N (fan-out) | N (per referencing Contact) | 0 | 0 (non-root tombstone) |
| Country | 0 (no refs) or N (fan-out via Address) | N (per Address → Contact chain) | 0 | 0 (non-root tombstone) |
| EmailPhone | 1 (per parent Contact) | 1 (per parent Contact) | 0 | 1 (re-emits parent Contact without deleted EmailPhone) |
| EmailPhoneType | 0 (no refs) or N (fan-out) | N (per EP → Contact chain) | 0 | 0 (non-root tombstone) |
| EPSG (junction) | 1 (if active=1) or 0 (if active=0) | 1 (active flag) | 0 | 0 (non-root tombstone) |
| SubscriptionGroup | 0 (no refs) or N (fan-out via EPSG → EP) | N (per chain) | 0 | 0 (non-root tombstone) |

### Propagation Chain Summary

```
Hospital → Contact [ROOT]
ContactTitle → Contact [ROOT]
Country → Address → Contact [ROOT]
EmailPhoneType → EmailPhone → Contact [ROOT]
SubscriptionGroup → EmailPhoneSubscriptionGroup → EmailPhone → Contact [ROOT]
Animal → Contact [ROOT] (gating)
```
