-- Case notes, and archiving. Archiving is a state, not a status: an archived
-- case keeps its status, so that status returns when it is unarchived.
ALTER TABLE cases
    ADD COLUMN notes TEXT,
    ADD COLUMN archived_at TIMESTAMPTZ;

UPDATE cases SET archived_at = updated_at WHERE status = 'archived' AND deleted_at IS NULL;

-- An archived case cannot be trashed, nor a trashed one archived.
ALTER TABLE cases
    ADD CONSTRAINT cases_not_archived_and_trashed CHECK (archived_at IS NULL OR deleted_at IS NULL);

-- "active" now describes a case that is neither archived nor trashed, so the
-- status of that name becomes "in_progress".
CREATE TYPE case_status_new AS ENUM ('in_progress', 'on_hold', 'complete');
ALTER TABLE cases
    ALTER COLUMN status DROP DEFAULT,
    ALTER COLUMN status TYPE case_status_new
        USING (CASE status::text WHEN 'complete' THEN 'complete' ELSE 'in_progress' END)::case_status_new,
    ALTER COLUMN status SET DEFAULT 'in_progress';
DROP TYPE case_status;
ALTER TYPE case_status_new RENAME TO case_status;

ALTER TYPE activity_action ADD VALUE 'archived' AFTER 'updated';
ALTER TYPE activity_action ADD VALUE 'unarchived' AFTER 'archived';

-- The views mean "not in the trash and not beneath anything in the trash",
-- which is what reading requires, so they are renamed to say so. Views built
-- on them follow the new names.
ALTER VIEW active_cases RENAME TO visible_cases;
ALTER VIEW active_people RENAME TO visible_people;
ALTER VIEW active_life_events RENAME TO visible_life_events;
ALTER VIEW active_documents RENAME TO visible_documents;
ALTER VIEW active_claim_lines RENAME TO visible_claim_lines;

-- An active case is visible and not archived. Every write to a case or
-- anything in it requires its case to be active (architecture.md, Module
-- Boundaries).
CREATE VIEW active_cases AS
    SELECT c.id
    FROM cases c
    WHERE c.deleted_at IS NULL AND c.archived_at IS NULL;
