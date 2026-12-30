ALTER TABLE ads ADD COLUMN first_classified_at TEXT;
UPDATE ads SET first_classified_at = COALESCE(classified_at, first_seen) WHERE label IS NOT NULL OR classified_at IS NOT NULL;
