# Domain Model

## Field Types

Two date types are used in the entity tables below, in addition to the usual scalar types.

| Type | Meaning |
|---|---|
| partial date | A date known to year, year-month, or full-date precision: `1890`, `1890-03`, or `1890-03-15`. |
| qualified date | A partial date plus a qualifier (`exact`, `about`, `before`, `after`, `between`) and, for `between` only, a second partial date marking the end of the range. Stored as three columns: `<field>`, `<field>_qualifier`, `<field>_end`. |

## Entities

### User
An authenticated user of the application. All users have shared access to all cases — no per-user permissions or workspaces for MVP. Users are created via a CLI command, not through a registration flow.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| email | text | unique; used as login identifier |
| first_name | text | |
| last_name | text | |
| password_hash | text | bcrypt |
| created_at | timestamp | |
| updated_at | timestamp | |

---

### ActivityLog
An append-only record of a write action performed by a user. Captured on every create, update, archive, unarchive, delete, restore, and permanent delete across all case-scoped entities, in the same database transaction as the change it records. Display (activity feed UI) is deferred post-MVP; data capture is required from Milestone 2 onward.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| user_id | uuid | FK → User |
| action | enum | created, updated, archived, unarchived, deleted (moved to trash), restored, permanently_deleted, signed_off, sign_off_withdrawn, sign_off_lapsed |
| entity_type | enum | case, person, person_relationship, life_event, document, file_attachment, claim_line, application |
| entity_id | uuid | ID of the affected entity |
| entity_name | text | Human-readable label at the time of the action (e.g. "Birth life event for Giuseppe Rossi", "Italian Birth Certificate") |
| changes | jsonb? | Field-level diffs for updates, listing only fields whose value changed: `[{"field": "first_name", "from": "Mario", "to": "Luigi"}]`; null for all other actions |
| created_at | timestamp | |

---

### CaseDeletionRecord
A permanent record that a Case was permanently deleted. Written in the same transaction as the deletion, whether a user deleted the case or the 30-day purge did. It has no foreign key to Case, so it survives the deletion, and it is never updated or deleted. It identifies the case and nothing more: no personal data beyond the case title is stored.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | ID of the deleted Case; not a foreign key |
| case_title | text | title at the time of deletion |
| deleted_by | uuid? | FK → User; null when deleted by the automatic purge |
| deleted_at | timestamp | |
| people_count | integer | People deleted with the case |
| life_events_count | integer | LifeEvents deleted with the case |
| documents_count | integer | Documents deleted with the case |
| files_count | integer | FileAttachments deleted with the case |

---

### Case
The top-level container for a document collection effort. A case explores candidate root ancestors and pursues exactly one of them. Each applicant claims through that ancestor by one ClaimLine, and applicants are grouped into Applications.

Archiving is a state, not a status. An archived case keeps its status, is hidden from the default case list, and is read-only until it is unarchived.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| title | text | |
| status | enum | in_progress, on_hold, complete; default `in_progress` |
| pursued_root_person_id | uuid? | FK → Person; the root ancestor this case pursues; null until chosen |
| notes | text? | |
| archived_at | timestamp? | null = not archived; set = archived |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |
| deleted_at | timestamp? | null = not trashed; set = trashed |

---

### ClaimLine
One applicant's claim through one root ancestor: the applicant, the root ancestor, and the exact path of people between them. Eligibility is judged for the whole path, because events anywhere along it can break the chain, so siblings with the same root ancestor have separate ClaimLines that may reach different outcomes. An applicant may have ClaimLines to several root ancestors.

`root_person_id` is the root ancestor ("Root Ancestor" in the UI). The path is stored as ClaimLineMembers. When a ClaimLine is created, its path is found from the parent-child relationships: if there is exactly one, it is used; if there are several, because relatives married somewhere along the line, the user chooses one; if there is none, the ClaimLine cannot be created.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| applicant_person_id | uuid | FK → Person; immutable after creation |
| root_person_id | uuid | FK → Person; immutable after creation |
| status | enum | not_yet_researched, researching, paused, ineligible, eligible |
| notes | text? | |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |
| deleted_at | timestamp? | null = not trashed; set = trashed |

**Deferred:** `pursued` (a stored choice of line) and `path_key` (the path's person IDs in order, unique within the Case). Add when an applicant may have several ClaimLines to one root ancestor.

---

### ClaimLineMember
One person on a ClaimLine's path. Members are created with their ClaimLine and never edited, and have no soft-delete.

| Field | Type | Notes |
|---|---|---|
| claim_line_id | uuid | FK → ClaimLine |
| person_id | uuid | FK → Person |
| position | integer | 0 = the root ancestor; the highest position = the applicant |

---

### Application
One submission: one venue, one physical set of documents, and one or more applicants. A case may have several, for example relatives who must apply at different consulates, or groups limited by a venue's cap on applicants per document set. Each applicant takes part through their pursued ClaimLine, which supplies their path.

An Application's Documents are derived, not stored. Its status is derived from them and from whether a user has signed it off (see Applications under Domain Rules). Applications have no soft-delete: deleting one is immediate and permanent, and the UI says so before the user confirms.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| name | text | e.g. "New York consulate: Sofia and children" |
| venue_type | enum | consulate, comune, court, other |
| venue | text? | e.g. "Consulate General, Chicago" |
| notes | text? | |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |

---

### ApplicationApplicant
The applicants of an Application. A bare join table with no soft-delete.

| Field | Type | Notes |
|---|---|---|
| application_id | uuid | FK → Application |
| person_id | uuid | FK → Person in the same Case |
| case_id | uuid | FK → Case |

---

### ApplicationSignOff
A user's statement that they reviewed an Application and it is ready to submit. An Application has at most one current sign-off, the one with no `ended_at`. Ended ones are kept until the Application is deleted.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| application_id | uuid | FK → Application |
| signed_off_by | uuid | FK → User |
| signed_off_at | timestamp | |
| note | text? | required when any applicant's pursued ClaimLine is not eligible |
| basis | jsonb | the applicants, their ClaimLines and statuses, and the Documents at the time |
| ended_at | timestamp? | null = current |
| ended_by | uuid? | FK → User; who withdrew it, or made the change that ended it |
| end_reasons | jsonb? | `withdrawn`, or what changed |

---

### Person
A person in the lineage graph, scoped per case for MVP. `first_name` and `last_name` are working identity — not verified facts. Recorded name data lives on Document. Persons cannot be reassigned across Cases.

A Person has no birth or death fields of its own. Birth date, birth place, death date, and death place are the `event_date` and `event_place` of the Person's birth and death LifeEvents. The person form shows and edits them, creating or updating those LifeEvents behind the scenes.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| first_name | text | |
| last_name | text | |
| notes | text? | |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |
| deleted_at | timestamp? | null = not trashed; set = trashed |

**Deferred:** `canonical_person_id` (nullable FK → Person) for cross-case linking. Add when needed.

---

### PersonRelationship
Parent-child relationships only. Supports multiple parents per person to handle branching lineage lines. Marriages and other relationships are captured via LifeEvent, not here.

PersonRelationship is a bare join table with no soft-delete. Deletions are hard-deletes; the user re-adds the relationship if removed by mistake. The UI exposes a **Parents** field per Person (up to 2 selectable People within the same Case) and a **Children** field (unlimited). Circular reference validation (ancestor/descendant cycles) is enforced in the application layer.

| Field | Type | Notes |
|---|---|---|
| person_id | uuid | FK → Person |
| parent_id | uuid | FK → Person |
| case_id | uuid | FK → Case |

---

### LifeEvent
A significant event in a person's life that may require one or more documents to prove. The event's subject (`person_id`) is the Person it belongs to. A divorce is recorded on the marriage event it ended, not as a separate event.

A spouse is usually not a Person record: their details are stored as flat fields on the marriage event. When the case keeps records of the spouse's own, such as an ancestor on a ClaimLine's path or a candidate root ancestor, the spouse is a Person, and the marriage event links to them through `spouse_person_id`. There is then one marriage event and one set of Documents for the marriage, shown under both people. On those Documents the second spouse is recorded as a DocumentNamedPerson with role `spouse`, linked to their Person.

LifeEvent dates are working beliefs, not recorded facts, so they are qualified dates that can start approximate and be narrowed as documents arrive.

A LifeEvent may be reassigned to a different Person within the same Case. Cross-case reassignment is not permitted.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| person_id | uuid | FK → Person, the event's subject; reassignable within same Case |
| event_type | enum | birth, marriage, death, naturalization, immigration, other |
| event_date | qualified date? | |
| event_place | text? | |
| spouse_person_id | uuid? | FK → Person in the same Case; marriage events only; set when the spouse is a Person in the case |
| spouse_name | text? | marriage events only; used when `spouse_person_id` is null |
| spouse_birth_date | qualified date? | marriage events only; used when `spouse_person_id` is null |
| spouse_birth_place | text? | marriage events only; used when `spouse_person_id` is null |
| divorce_date | qualified date? | marriage events only; set when the marriage ended in divorce |
| divorce_place | text? | marriage events only; where the divorce was granted |
| notes | text? | |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |
| deleted_at | timestamp? | null = not trashed; set = trashed |

---

### DocumentStatus
Defines the status options available for each phase of a Document. Each status belongs to a specific phase (`official_copy`, `amendment`, `apostille`, `translation`) or to all phases (`any`). System statuses are seeded at migration time and cannot be edited or deleted. Progress logic operates on `progress_bucket`.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| label | text | display name |
| phase | enum | official_copy, amendment, apostille, translation, any — `any` statuses appear in all four phase pickers |
| is_system | boolean | true for seeded system statuses |
| system_key | text? | set only for the system statuses the backend references by key: the four phase defaults, used at document creation, and Not Required (`not_required`), which on the official copy phase means a Document is not needed; null for all others |
| progress_bucket | enum | not_started, in_progress, complete |
| created_at | timestamp | |

**System statuses (seeded at migration):**

| label | phase | system_key | progress_bucket |
|---|---|---|---|
| Not Started | official_copy | official_copy_default | not_started |
| Not Started | apostille | apostille_default | not_started |
| Not Started | translation | translation_default | not_started |
| Unknown | amendment | amendment_default | not_started |
| Required — Not Started | amendment | — | not_started |
| Researching | official_copy | — | in_progress |
| Researching | amendment | — | in_progress |
| Requested | official_copy | — | in_progress |
| Requested | amendment | — | in_progress |
| Sent | apostille | — | in_progress |
| Sent | translation | — | in_progress |
| Ready for Review | any | — | in_progress |
| Complete | any | — | complete |
| Not Required | any | not_required | complete |

The `apostille` phase is labelled "Apostille / Legalization" in the UI. It also covers consular legalization, the equivalent step for countries outside the Apostille Convention.

**Deferred:** Admin UI for managing user-defined statuses. Custom statuses will specify a phase and a progress_bucket. The table is ready for it; the UI is post-MVP.

---

### Document
A specific official record belonging to a Person, optionally grouped under a LifeEvent. `recorded_*` fields capture data exactly as recorded in the document, as shown on the current submission file, in the original document's original language only. Translations and apostilles do not contribute to recorded metadata. In the UI these fields sit under the heading "As recorded in document".

`details_checked` is a user's attestation that they compared the recorded details against the scan: the `recorded_*` fields and the Document's DocumentNamedPerson entries. It is labelled "Details checked against scan" in the UI. It is set by a user, independently of phase statuses. When it is set, the system records who set it, when, and which submission file was current at the time; clearing it clears these too. A save that changes any `recorded_*` field clears it, unless the same save sets it, which records a new check.

Each of the four phases carries three things: its status, the date it entered that status, and an optional reference such as an order or case number.

Several values are derived, not stored: whether the Document is needed, its readiness status (see Readiness under Domain Rules), the age of the current copy, and the number of copies required.

A Document may be limited to chosen Applications. This is for copies that diverge: the user limits the original to one Application, then adds a second Document for the other.

A Document may be reassigned to a different LifeEvent within the same Case, including one belonging to a different Person. When reassigned cross-person, `person_id` and `life_event_id` are updated atomically. Setting `life_event_id` to null ungrouped the Document under the Person with no event association.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| case_id | uuid | FK → Case |
| person_id | uuid | FK → Person; updated atomically when reassigned to an event under a different Person |
| life_event_id | uuid? | FK → LifeEvent; null = ungrouped; reassignable within same Case |
| official_copy_status_id | uuid | FK → DocumentStatus (phase=official_copy or any); default: Not Started |
| official_copy_status_since | timestamp | when the phase entered its current status; set automatically, correctable |
| official_copy_reference | text? | order, case, or tracking number for this phase's request |
| amendment_status_id | uuid | FK → DocumentStatus (phase=amendment or any); default: Unknown |
| amendment_status_since | timestamp | when the phase entered its current status; set automatically, correctable |
| amendment_reference | text? | order, case, or tracking number for this phase's request |
| apostille_status_id | uuid | FK → DocumentStatus (phase=apostille or any); default: Not Started |
| apostille_status_since | timestamp | when the phase entered its current status; set automatically, correctable |
| apostille_reference | text? | order, case, or tracking number for this phase's request |
| translation_status_id | uuid | FK → DocumentStatus (phase=translation or any); default: Not Started |
| translation_status_since | timestamp | when the phase entered its current status; set automatically, correctable |
| translation_reference | text? | order, case, or tracking number for this phase's request |
| document_type | enum | birth_certificate, marriage_certificate, naturalization, death_certificate, non_naturalization_certificate, divorce_record, court_order, other |
| title | text | |
| for_submission | boolean | default true; false = tracked but not part of any application packet |
| issuing_authority | text? | |
| issue_date | partial date? | when this certified copy was issued; a full date allows the copy's age to be calculated |
| registration_date | partial date? | when the event was entered in the register (may differ from the event date) |
| recorded_given_name | text? | as recorded in the document, original language |
| recorded_surname | text? | as recorded in the document, original language |
| recorded_birth_date | partial date? | the Person's birth date as recorded in the document |
| recorded_age | integer? | the Person's age as recorded in the document, for documents that give an age ("age at last birthday") instead of, or as well as, a birth date |
| recorded_birth_place | text? | as recorded in the document |
| details_checked | boolean | default false; set by a user |
| details_checked_at | timestamp? | |
| details_checked_by | uuid? | FK → User |
| details_checked_file_id | uuid? | FK → FileAttachment; the submission file that was current when the check was made; null if none had been uploaded |
| notes | text? | AKA variants, discrepancies, amendment history narrative |
| version | integer | increases on every change; used to detect concurrent edits |
| created_at | timestamp | |
| updated_at | timestamp | |
| deleted_at | timestamp? | null = not trashed; set = trashed |

---

### DocumentNamedPerson
A person named in a Document other than its own subject, with what the document records about them: the parents on a birth certificate, the spouse and the couple's parents on a marriage certificate. The Document's own subject is described by the `recorded_*` fields on Document itself.

An entry may be linked to a Person in the same Case when the named person is one. The link is what allows everything recorded about a Person, in their own documents and in documents that merely mention them, to be compared. It is optional because many named people (spouses, parents outside the line) are not Person records.

Entries belong to their Document. They are edited in the document form under "Other people named in this document", saved with the Document, and deleted with it. They have no soft-delete.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| document_id | uuid | FK → Document |
| role | enum | father, mother, spouse, other; relative to the Document's subject |
| role_label | text? | required when role is `other` (e.g. "bride's father") |
| person_id | uuid? | FK → Person in the same Case; null when the named person is not in the case; set to null if that Person is permanently deleted |
| recorded_given_name | text? | as recorded in the document, original language |
| recorded_surname | text? | as recorded in the document, original language |
| recorded_birth_date | partial date? | as recorded in the document |
| recorded_age | integer? | as recorded in the document |
| recorded_birth_place | text? | as recorded in the document |
| created_at | timestamp | |
| updated_at | timestamp | |

---

### DocumentApplication
Limits a Document to chosen Applications in its Case. A Document with no entries is for every Application that needs it. A bare join table with no soft-delete: `document_id`, `application_id`, `case_id`.

---

### FileAttachment
A physical file attached to a Document. There are two kinds.

A **submission** file is a full scan of the document as it would be submitted with the application. The physical document grows as it is apostilled and translated, and it is re-scanned in full at each stage, so each upload is a new version of the same thing. The newest upload is the current version; earlier versions are retained and any of them can be restored, which makes it current again without deleting anything. A Document has at most one current submission file. A submission file must be a PDF.

A **supporting** file is anything else worth keeping with the document, such as evidence or request forms. A Document may have any number of them. They have no versions. A supporting file may be a PDF or an image.

| Field | Type | Notes |
|---|---|---|
| id | uuid | |
| document_id | uuid | FK → Document |
| storage_key | text | object storage path |
| filename | text | name the file was uploaded with; never used in exports |
| content_type | text | |
| size_bytes | integer | |
| kind | enum | submission, supporting |
| is_current | boolean | submission files only; at most one true per Document, enforced by the database |
| notes | text? | |
| uploaded_by | uuid | FK → User |
| uploaded_at | timestamp | |

---

## Domain Rules

### General

1. `recorded_*` fields always reflect the original document in its original language. Never populate from translations or apostilles.
2. `Document.details_checked` is set by a user. It is cleared by the system only when the recorded details may no longer match the scan: by a save that changes a `recorded_*` field without setting the check again, and by the upload of a new submission file that the uploader flags as changing the recorded details.
3. A divorce is recorded on the marriage LifeEvent it ended (`divorce_date`, `divorce_place`); there is no divorce event type.
4. PersonRelationship is parent-child only.
5. Person records are scoped per case for MVP.
6. A Person's birth and death facts live on LifeEvents. A Person has at most one birth event and at most one death event. Adding a second, changing an event's type, moving an event to another Person, or restoring one from the trash is refused when it would break this.
7. Case, Person, LifeEvent, Document, ClaimLine, and Application each carry a `version` that increases on every change. A change must state the version it was based on. If the record has changed since, the change is refused and nothing is saved, so one user's save never silently overwrites another's. A family link belongs to both people it joins, so adding or removing one counts as a change to both. A Person's birth and death events are part of the Person, so a change to either counts as a change to the Person too.

### Cases

8. A Case pursues at most one root ancestor, named by `pursued_root_person_id`. It is null until chosen, must be the root ancestor of at least one visible ClaimLine in the Case, and can be changed or cleared at any time. When its last visible ClaimLine is trashed or hidden, it is cleared in the same transaction.
9. No two applicants in a Case claim through different root ancestors. This is enforced by the Case's pursued root ancestor: only ClaimLines to it are pursued.
10. An archived Case is not active. It is hidden from the default case list but can still be opened, and it is read-only: nothing in it can be added, changed, deleted, restored, or permanently deleted, and the Case itself cannot be edited or trashed, until it is unarchived. Archiving does not change the Case's status. Neither an archived Case nor anything in its trash is ever purged. Its trashed records appear in its own trash view, not the global one.

### Claim Lines

11. A ClaimLine's path is a chain of parent-child relationships from its root ancestor down to its applicant. No two ClaimLines in a Case may have the same path. Only visible people are considered when a path is found, and the applicant and root ancestor must be different people.
12. For now, a Case has at most one ClaimLine per applicant and root ancestor. A hidden ClaimLine counts; a trashed one does not. Restoring a ClaimLine is refused if this would be broken, if anyone on its path is trashed, or if a relationship on its path no longer exists. This restriction is temporary: several per pair, each with a different path, is planned.
13. A ClaimLine is pursued when its root ancestor is the Case's pursued root ancestor. This is derived, not stored, and does not depend on the ClaimLine's status, which the user can change at any time. The user is alerted when a pursued ClaimLine is not eligible, but nothing is refused because of it.
14. A parent-child relationship used by the path of any ClaimLine that is not trashed cannot be removed. The refusal names the ClaimLines that depend on it.
15. A ClaimLine is visible only while its applicant, its root ancestor and every person on its path are visible. While anyone on the path is trashed, the ClaimLine is hidden and frozen.
16. Permanently deleting a Person permanently deletes every ClaimLine whose path includes them.

### Applications

17. An Application's applicants are Persons in the same Case. Each takes part through their pursued ClaimLine. An applicant without one contributes no Documents, and the Application reports this prominently. While an applicant has no visible pursued ClaimLine, the Application stays `preparing`.
18. An Application's Documents are the needed, for-submission Documents of every Person on its applicants' pursued paths, together with those of every shared marriage where either spouse is on one of those paths, each counted once. People shared by several applicants' paths, such as a parent and child applying together, contribute their Documents once. A Document limited to chosen Applications belongs only to those, and only where it would otherwise belong. When an Application is deleted, a Document limited only to it is no longer limited.
19. An Application's status is `ready_for_review` when it has at least one applicant and one Document, every applicant has a visible pursued ClaimLine, and every Document is ready. Otherwise it is `preparing`. It is reported with the number ready out of the total. A user can sign off an Application that is ready for review, which makes it `ready_for_submission`. If any applicant's pursued ClaimLine is not eligible, the user is warned and must give a note. A sign-off can be withdrawn at any time. It lapses, in the same transaction as the change, when a Document stops being ready, the Application's Documents, applicants or their pursued ClaimLines change, or one of those ClaimLines changes to any status other than `eligible`. A lapsed sign-off does not return if the change is undone. Wherever the status is shown, any ClaimLine that is not eligible is shown with it, together with the sign-off's note.
20. The number of copies required of a Document is the number of Applications in the Case whose Documents include it. A Document's phases describe its set of copies as a whole. The Applications are named with it.

### Marriages and Spouses

21. A spouse is a Person record only when the case keeps records of their own. Otherwise their details live on the marriage LifeEvent as flat fields (`spouse_name`, `spouse_birth_date`, `spouse_birth_place`).
22. When both spouses are Persons in the Case, the marriage is a single LifeEvent with `person_id` set to one and `spouse_person_id` set to the other. The flat spouse fields are not used; the spouse's name and birth details come from the linked Person. Setting `spouse_person_id` together with any flat spouse field is refused.
23. `spouse_person_id` must refer to a Person in the same Case, other than the event's `person_id`.
24. A Person's LifeEvents are those where they are the `person_id` or the `spouse_person_id`. A shared marriage and its Documents appear under both people.
25. A flat-field spouse can be promoted to a Person by creating the Person and then linking the marriage to them; the save that sets the link clears the flat fields. A one-step promotion is deferred.
26. A shared marriage is hidden, frozen, or permanently deleted along with a Person only when that is true of both spouses. If one spouse is trashed, the marriage stays visible under the other. If one spouse is permanently deleted, the marriage and its Documents stay with the surviving spouse, who becomes the event's `person_id` if they were not already, and the deleted spouse's name, birth date, and birth place are kept in the flat spouse fields.

### Document Phases

27. A Document always has four non-nullable phase status fields. All four are initialized at creation with their phase default: official_copy → Not Started, amendment → Unknown, apostille → Not Started, translation → Not Started.
28. Document phase status transitions are free — any status to any status within the same phase. No state machine is enforced.
29. A phase status of "Not Required" (progress_bucket: complete) signifies that phase does not apply to this document. For the official_copy phase, "Not Required" means the entire document is not needed for the case.
30. A `phase` of `any` on a DocumentStatus means the status appears in all four phase pickers.
31. System DocumentStatus entries cannot be edited or deleted by users.
32. User-defined DocumentStatus entries are global (shared across all cases). The admin UI for creating them is deferred post-MVP.
33. Each phase records when it entered its current status. This is set to the current time whenever the status changes, and a user may correct it, for example to back-date a request entered late; a correction may not be in the future. How long a phase has been in its status is derived from it.
34. Each phase has an optional free-text reference for the order, case, or tracking number of its request.

### Readiness

35. A Document is in the packet when it is for submission and needed; it is needed unless its official copy phase is "Not Required" (rule 29). Every Document in the packet has a readiness status, which says whether it is ready to be submitted, derived from its phase statuses and `details_checked`:

    | Status | Rule |
    |---|---|
    | ready | All four phases are in the `complete` progress bucket (Complete or Not Required), and `details_checked` is true |
    | not_started | All four phases are in the `not_started` progress bucket |
    | in_progress | Anything else |

36. A Document in the packet that is not ready reports why: each phase that is not complete, and whether the details have been checked.
37. Readiness does not depend on whether a file has been uploaded. A ready Document with no submission file is reported by the Application Files export.
38. Case progress is the count of the case's visible Documents in the packet in each readiness status. A Case with no Documents in the packet reports zero in every status.
39. The outstanding list for a case contains every Document in the packet that is not ready. Each appears once, under the earliest thing it is waiting on, in this order: official copy, amendment, apostille, translation, details check. It has been waiting since the phase it is waiting on entered its current status; when it is waiting on the details check, since the last of its phases entered its current status. The list can be grouped by that stage or by Person, and sorted by how long each Document has been waiting.
40. A Document that is not for submission, or not needed, is outside the packet. It is tracked like any other, but has no readiness, is not counted in case progress or listed as outstanding, belongs to no Application's Documents, and is left out of the Application Files export. It appears in the All Files export.
41. The age of a Document's current copy is derived from `issue_date` when that is a full date. It is reported in days and need only be broadly accurate. It is shown wherever an Application's Documents are listed. The app applies no age limit; whether a copy is too old for a venue is the user's judgement.

### Files

42. Files are uploaded directly to object storage via the backend using multipart form upload. Presigned URLs are not used for MVP.
43. Object storage buckets must have server-side encryption (SSE) enabled. This is a deployment requirement, not enforced in application code.
44. Uploading a submission file makes it the current version. Earlier versions are retained, never deleted, and any of them can be restored to current.
45. A Document has at most one current submission file. This is enforced by the database.
46. A submission file must be a PDF. A supporting file must be a PDF or an image. The file's content is checked, not only its name.
47. The maximum upload size is a deployment setting.
48. When uploading a submission file, the user may flag it as changing the recorded details. Doing so clears `details_checked`.
49. Uploading a file never changes a phase status.

### Exports

50. The Application Files export is produced for one Application. It contains the current submission file of every ready Document among the Application's Documents, and nothing else. It can be produced whatever the Application's status.
51. The export is a ZIP containing the files and a manifest. The manifest covers every one of the Application's Documents: each Document included, with its file name and the age of its copy, and each Document left out, with the reason (not ready, or ready but with no submission file). It also states the Application's status, any ClaimLine that is not eligible, and the sign-off's note.
52. Exported files are named by the app: packet order, generation, the subject's surname and given name, and the document type, for example `04 G2 Rossi Antonio - Birth Certificate.pdf`. Generation is counted from the root ancestor, who is generation 1, so a name does not depend on which applicant is applying. The Document's title is appended for the `court_order` and `other` types.
53. Packet order runs from the root ancestor down to the applicants, and matches the order of the manifest. Within a generation, Documents are grouped by Person, then ordered by the date of their LifeEvent, with undated ones last. A Person on several paths takes their earliest generation. A shared marriage's Documents are listed once, with the first spouse on a path.
54. The ZIP, and the single folder inside it, are named for the Case and the Application.
55. The All Files export for a case contains every FileAttachment of every Document: all submission file versions and all supporting files.

### Dates

56. A partial date may be a year, a year and month, or a full date. A less precise date is compatible with any more precise date that falls within it: `1890` is compatible with `1890-03-15`.
57. Working dates are qualified dates. These are `LifeEvent.event_date`, `LifeEvent.spouse_birth_date`, and `LifeEvent.divorce_date`.
58. Document dates (`issue_date`, `registration_date`, `recorded_birth_date`) are partial dates with no qualifier. They transcribe what the document says.
59. A recorded age is stored as the number the document gives, never converted to a birth year. An age implies a twelve-month birth window that usually spans two calendar years. When the Document's LifeEvent has an exact full date, the UI shows that window next to the age: age 25 at an event on 1921-06-10 implies a birth between 1895-06-11 and 1896-06-10.

### Recorded Details

60. A Document's recorded details are its own `recorded_*` fields, which describe its subject, and its DocumentNamedPerson entries, which describe the other people it names. `details_checked` attests to all of them.
61. A DocumentNamedPerson may be linked only to a Person in the same Case, and not to the Document's own subject.
62. Everything recorded about a Person is the `recorded_*` fields of that Person's own Documents together with every DocumentNamedPerson entry linked to them, one row per mention, with the recorded name, the birth date or the age with its implied birth window, and the birth place. The Person's birth certificate is listed first and marked as the reference, since their other documents must agree with it. Rows are shown in groups, one per individual, so that what different documents record about the same individual can be compared even when that individual is not a Person. A group is headed by the Person's working name, or by the marriage's spouse name when the individual is not a Person; the heading is not compared. A Document appears on as many rows as the people it mentions. Two views show these groups:
    - The person screen shows the Person's own group, then their parents (the father and mother entries on the Person's own Documents, and each parent's own rows when the parent is a Person), then their spouses and the other parent of their children (each marriage's spouse details, the spouse entries on the Person's own Documents, and the parent entries on their children's Documents that are not linked to the Person).
    - The claim line view shows the path from the root ancestor down to the applicant: each Person on the path has their own group, followed by a group for the other parent of the next Person on the path, gathered as on the person screen. Other spouses are not shown. Each mention appears once, in the group of the individual it describes.

    In both views the recorded details can be edited in place, each row saved on its own with its record's version. Derived values, such as a birth window, are not editable. Comparison is by eye; automatic discrepancy flagging is deferred post-MVP.
63. Changes to a Document's DocumentNamedPerson entries are logged as part of that Document's `updated` ActivityLog entry.

### Activity Log

64. ActivityLog entries are append-only. They are never updated. They are removed only when their Case is permanently deleted.
65. `ActivityLog.entity_name` is captured at the time of the action and is not updated if the entity is later renamed or deleted.
66. `ActivityLog.changes` stores field-level diffs for `updated` actions only, with the old and new value of each field whose value changed. It is null for all other actions.
67. Activity log entries are written for all write operations on case-scoped entities (cases, people, person relationships, life events, documents, file attachments, claim lines, applications), including archive, unarchive, restore, and permanent delete. Permanently deleting a record also logs a `permanently_deleted` entry for each record deleted with it.
68. An activity log entry is written in the same database transaction as the change it records. If either fails, neither is saved.

### Soft-delete and Trash

69. Case, Person, LifeEvent, Document, and ClaimLine have a `deleted_at` column. A null value means not trashed; a non-null value means trashed. Application, ApplicationSignOff, ClaimLineMember, PersonRelationship, DocumentNamedPerson, DocumentApplication, and FileAttachment have no soft-delete.
70. All read queries filter `WHERE deleted_at IS NULL`. Trashed entities are excluded from normal results and only appear in the trash view.
71. Only directly-deleted entities appear in the trash. Children of a trashed entity are hidden implicitly — their own `deleted_at` remains null and they do not appear in the trash independently.
72. A trashed entity and all its implicitly-hidden children are frozen: no edits, no reassignment, no new children may be added until the parent is restored.
73. Restoring a trashed entity automatically restores all implicitly-hidden children (they were never independently deleted).
74. Trashed entities are permanently hard-deleted after 30 days. All descendant entities are permanently deleted via DB-level `ON DELETE CASCADE` foreign keys.
75. Permanently deleting a Document, directly or through a parent, also deletes its files from object storage.
76. Permanently deleting a Case, by a user or by the 30-day purge, writes a CaseDeletionRecord in the same transaction. The case's ActivityLog entries are deleted with it.
77. If a LifeEvent is permanently deleted, its Documents are also permanently deleted (CASCADE). If the user wants a Document to survive the deletion of its LifeEvent, they must reassign the Document to another event (or ungroup it) before deleting the event.
78. Before a Person or LifeEvent is moved to the trash or permanently deleted, the user is told what goes with it: for a LifeEvent, the number of its Documents; for a Person, the number of their LifeEvents and Documents, any ClaimLine rooted at them, and any ClaimLine whose path includes them. For a Person, it also includes the Applications they are an applicant of.
79. If a user explicitly deletes a child entity while its parent is not trashed (e.g., deletes a Document while the Person and LifeEvent are not trashed), that child appears in the trash independently and follows its own 30-day clock.
80. PersonRelationship uses hard-delete only. Deleted relationships are gone immediately with no trash period.

### Reassignment

81. A LifeEvent may be reassigned to a different Person within the same Case. Cross-case reassignment is not permitted.
82. A Document may be reassigned to a different LifeEvent within the same Case, including one belonging to a different Person. When the target event belongs to a different Person, `person_id` and `life_event_id` are updated atomically in a single transaction.
83. A Document's `life_event_id` may be set to null to ungroup it from any event, leaving it associated with its Person only.
84. Reassignment is not permitted if the entity being moved or its target parent is trashed.
85. Reassignment is logged as an `updated` action in ActivityLog with the old and new parent ID(s) captured in `changes`.
86. PersonRelationship graph validation is enforced in the application layer: a Person may have at most 2 parents, and no Person may be both a direct ancestor and a direct descendant of the same Person (no circular relationships).

---

## MoSCoW

### Must (MVP)
- User, Case, ClaimLine, ClaimLineMember, Application, ApplicationApplicant, ApplicationSignOff, Person, PersonRelationship, LifeEvent, Document, DocumentNamedPerson, DocumentApplication, DocumentStatus, ActivityLog, CaseDeletionRecord
- Multi-user authentication (shared access, all users see all data, no per-user permissions); session-based
- Activity log data capture on all write operations, in the same transaction as the change (display deferred)
- Record versions, so concurrent edits are refused rather than silently overwritten
- Partial and qualified dates, and recorded ages
- Other people named in a document, and a comparison of recorded details for each person and along each claim line, editable in place
- Marriages between two people in a case (one shared marriage event)
- Case statuses, archiving, and case notes
- Claim lines as stored paths from root ancestor to applicant; one pursued line per applicant, all to the case's pursued root ancestor
- Applications: applicants grouped by venue, with derived documents, sign-off, and copies required
- Case list with status filter and title search
- Case overview (ClaimLine status summary + LifeEvents without documents)
- Document readiness and case progress (summary counts and outstanding list by stage)
- Request tracking on each phase: date entered, time waiting, reference number
- The "for submission" flag on documents
- Production deployment readiness (see the Deployable milestone in `milestones.md`)

### Should (first releases after the MVP)
- FileAttachment: file upload to S3-compatible storage via multipart form, server-side encryption at rest; a versioned PDF submission file per document, plus supporting files; a single file can be opened in the browser or downloaded
- Application Files export per application (ZIP of ready documents' current submission files under generated names, with a manifest of every document: included or left out, and why)
- All Files export per case (ZIP)

### Could (post-MVP)
- Activity feed UI (per-case feed; per-entity feed)
- Checklist/Task entity for lightweight user-driven progress tracking
- Admin UI for managing user-defined DocumentStatus entries
- Several ClaimLines per applicant and root ancestor, each with a different path
- Async export job records with file manifest
- DocumentNameRecord — structured AKA / name variants per document (several recorded names for the same person)
- NameDiscrepancy records with severity and resolution status
- DocumentAmendment structured tracking
- `canonical_person_id` on Person for cross-case linking
- Global person/document scope across cases
- Second case type for eligibility workflow
- Automatic discrepancy flagging across documents
- Name-only people: someone named on documents without records of their own, linked from every mention, so discrepancies about them can be flagged automatically
- Presigned URL upload flow (if direct upload becomes a bottleneck)
- User registration flow
- User-management UI (add, disable, reset password)
- Roles with per-case access: admins see all cases, case managers see only their own
- Read-only client access to their own case, to track progress
- Two-factor login
- Case list filtering beyond status and title
- User-managed document types
- Grouping the outstanding list by person
- An action to promote a flat-field spouse to a Person in one step
- Restoring an earlier version of a submission file
- The life event form offering to add the event's expected document in the same step
- Documents attached to an application rather than a person (powers of attorney, application forms), and an Attorney File export that includes them
- A link from amended documents to the court order that amended them
- Document age limits per application, with warnings (a planned submission date, and documents marked as needing a recent copy)
- A case-wide view of the age of every document's current copy
- An option for the claim line view to show every marriage of the people on the path, not only the one that continues the line
- A prompt to reset the later phases when an official copy is replaced
- Expense tracking per request (fees, shipping, invoicing)
- Physical location of a document (with domestic team, with overseas team, with attorney, with client; user-defined options later)
- Copies obtained per document, and flagging a shortfall against copies required
- Outstanding list per application
- A user-set number of copies required
- Adding a document from outside the path to an application
- A strict review option requiring details to be checked by someone other than the person who entered them
- A scan viewer embedded beside the document form
- Interface languages other than English

### Won't (MVP)
- RequirementSpec / CaseRequirement — adds complexity for little MVP benefit; checklist covers the need
- Per-user permissions, workspaces, or case assignments
- Public sharing portals
- Google Drive / GEDCOM / GRAMPS integration
- Full family tree builder
- Conditional requirement logic / rules engine
- OCR / AI extraction
- Workflow automation
- Microservices
