-- A birth certificate's event is its subject's birth, so the date is stored
-- once, as the document's recorded event date.

-- Where the two dates differ the event date is kept, and the details need
-- checking against the scan again.
UPDATE documents d SET
    details_checked = FALSE, details_checked_at = NULL, details_checked_by = NULL,
    updated_at = NOW(), version = version + 1
FROM recorded_individuals r
WHERE r.document_id = d.id AND r.role = 'subject' AND d.document_type = 'birth_certificate'
  AND d.details_checked AND r.birth_date <> d.recorded_event_date;

UPDATE documents d SET
    recorded_event_date = r.birth_date,
    updated_at = NOW(), version = version + 1
FROM recorded_individuals r
WHERE r.document_id = d.id AND r.role = 'subject' AND d.document_type = 'birth_certificate'
  AND d.recorded_event_date IS NULL AND r.birth_date IS NOT NULL;

DELETE FROM recorded_individuals r USING documents d
WHERE d.id = r.document_id AND d.document_type = 'birth_certificate' AND r.role = 'subject'
  AND num_nonnulls(r.name, r.age, r.birth_place) = 0;

UPDATE recorded_individuals r SET birth_date = NULL
FROM documents d
WHERE d.id = r.document_id AND d.document_type = 'birth_certificate' AND r.role = 'subject';
