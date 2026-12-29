-- A claim line now belongs to an applicant and stores the people between them
-- and the root ancestor. Neither can be worked out for a line that was saved
-- without them, so the migration stops if there are any.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM claim_lines) THEN
        RAISE EXCEPTION 'claim lines exist that have no applicant. Permanently delete them, or recreate the database, then migrate again.';
    END IF;
END $$;

-- The root ancestor a case pursues. Claim lines to it are the pursued ones.
ALTER TABLE cases RENAME COLUMN primary_root_person_id TO pursued_root_person_id;
ALTER TABLE cases RENAME CONSTRAINT cases_primary_root_person_id_fkey TO cases_pursued_root_person_id_fkey;

ALTER TABLE claim_lines
    ADD COLUMN applicant_person_id UUID NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    ADD CONSTRAINT claim_lines_two_people CHECK (applicant_person_id <> root_person_id);

-- For now, one claim line per applicant and root ancestor (domain model, rule 12).
CREATE UNIQUE INDEX claim_lines_applicant_root_key
    ON claim_lines (applicant_person_id, root_person_id) WHERE deleted_at IS NULL;

-- The people on a claim line's path, from the root ancestor (position 0) to the
-- applicant. A claim line is deleted with anyone on its path, which the
-- claimlines module does itself so that it is logged. The reference to people
-- is a safety net: it is checked at commit, and refuses to leave a path broken.
CREATE TABLE claim_line_members (
    claim_line_id UUID NOT NULL REFERENCES claim_lines(id) ON DELETE CASCADE,
    person_id     UUID NOT NULL REFERENCES people(id) DEFERRABLE INITIALLY DEFERRED,
    position      INTEGER NOT NULL CHECK (position >= 0),
    PRIMARY KEY (claim_line_id, position),
    UNIQUE (claim_line_id, person_id)
);
CREATE INDEX ON claim_line_members(person_id);

-- A claim line is hidden while anyone on its path is.
CREATE OR REPLACE VIEW visible_claim_lines AS
    SELECT cl.id, cl.case_id, cl.root_person_id, cl.applicant_person_id
    FROM claim_lines cl
    JOIN visible_people p ON p.id = cl.root_person_id
    WHERE cl.deleted_at IS NULL
      AND NOT EXISTS (
          SELECT 1 FROM claim_line_members m
          WHERE m.claim_line_id = cl.id AND m.person_id NOT IN (SELECT id FROM visible_people)
      );
