-- Applications: one submission each, to one venue, with one or more applicants.
CREATE TYPE venue_type AS ENUM ('consulate', 'comune', 'court', 'other');

CREATE TABLE applications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    case_id    UUID NOT NULL REFERENCES cases(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    venue_type venue_type NOT NULL,
    venue      TEXT,
    notes      TEXT,
    version    INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX ON applications(case_id);

-- The applications module removes a person who is permanently deleted, so that
-- it is logged. The reference to people is a safety net, checked at commit.
CREATE TABLE application_applicants (
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    person_id      UUID NOT NULL REFERENCES people(id) DEFERRABLE INITIALLY DEFERRED,
    case_id        UUID NOT NULL REFERENCES cases(id) ON DELETE CASCADE,
    PRIMARY KEY (application_id, person_id)
);
CREATE INDEX ON application_applicants(person_id);

-- A user's statement that an application is ready to submit. The one with no
-- ended_at is current; ended ones are kept.
CREATE TABLE application_sign_offs (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    signed_off_by  UUID NOT NULL REFERENCES users(id),
    signed_off_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    note           TEXT,
    basis          JSONB NOT NULL,
    ended_at       TIMESTAMPTZ,
    ended_by       UUID REFERENCES users(id),
    end_reasons    JSONB,
    CONSTRAINT ended_together CHECK (
        (ended_at IS NULL) = (ended_by IS NULL) AND (ended_at IS NULL) = (end_reasons IS NULL))
);
CREATE INDEX ON application_sign_offs(application_id);
CREATE UNIQUE INDEX one_current_sign_off ON application_sign_offs(application_id) WHERE ended_at IS NULL;

-- The applications a document is limited to. A document with no rows is for
-- every application that needs it.
CREATE TABLE document_applications (
    document_id    UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    case_id        UUID NOT NULL REFERENCES cases(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, application_id)
);
CREATE INDEX ON document_applications(application_id);

ALTER TYPE activity_entity_type ADD VALUE 'application';
ALTER TYPE activity_action ADD VALUE 'signed_off';
ALTER TYPE activity_action ADD VALUE 'sign_off_withdrawn';
ALTER TYPE activity_action ADD VALUE 'sign_off_lapsed';
