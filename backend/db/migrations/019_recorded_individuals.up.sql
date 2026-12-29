-- What a document records about each individual: its subject, their parents and
-- spouse and, for a shared marriage, the spouse's parents.
CREATE TYPE recorded_role AS ENUM ('subject', 'father', 'mother', 'spouse', 'spouse_father', 'spouse_mother');

CREATE TABLE recorded_individuals (
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    role        recorded_role NOT NULL,
    name        TEXT,
    birth_date  TEXT,
    age         INTEGER,
    birth_place TEXT,
    PRIMARY KEY (document_id, role),
    CONSTRAINT recorded_birth_date_form CHECK (is_partial_date(birth_date)),
    CONSTRAINT recorded_age_range CHECK (age BETWEEN 0 AND 150),
    CONSTRAINT something_recorded CHECK (num_nonnulls(name, birth_date, age, birth_place) > 0)
);

-- A document's own fields described its subject. The name becomes one value.
INSERT INTO recorded_individuals (document_id, role, name, birth_date, birth_place)
SELECT id, 'subject', name, birth_date, birth_place
FROM (SELECT id,
             NULLIF(concat_ws(' ', NULLIF(trim(recorded_given_name), ''), NULLIF(trim(recorded_surname), '')), '') AS name,
             recorded_birth_date AS birth_date,
             NULLIF(trim(recorded_birth_place), '') AS birth_place
      FROM documents) d
WHERE num_nonnulls(name, birth_date, birth_place) > 0;

ALTER TABLE documents
    DROP CONSTRAINT document_dates_form,
    DROP COLUMN recorded_given_name,
    DROP COLUMN recorded_surname,
    DROP COLUMN recorded_birth_date,
    DROP COLUMN recorded_birth_place,
    ADD COLUMN recorded_event_date TEXT,
    ADD COLUMN recorded_marriage_date TEXT,
    ADD CONSTRAINT document_dates_form CHECK (
        is_partial_date(issue_date) AND is_partial_date(registration_date) AND
        is_partial_date(recorded_event_date) AND is_partial_date(recorded_marriage_date));
