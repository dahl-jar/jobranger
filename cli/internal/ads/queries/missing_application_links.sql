SELECT
  id,
  source,
  source_id,
  title,
  company,
  location,
  published,
  deadline,
  url,
  description,
  label,
  summary,
  requires_master,
  is_programming_job,
  display_title,
  role_type,
  technologies,
  requirements,
  assessment,
  apply_url,
  apply_status,
  apply_checked_at,
  republished,
  first_seen,
  closed_at,
  first_classified_at,
  assessment_version
FROM ads
WHERE active = 1
  AND source = $source
  AND description IS NOT NULL
  AND apply_url IS NULL
  AND apply_status IS NULL
  AND description_attempts < $attempts
  AND is_programming_job = 1
  AND (label IS NULL OR label IN (SELECT value FROM json_each($target_labels)))
  AND role_type IN (SELECT value FROM json_each($target_roles))
  AND ($hide_masters = 0 OR requires_master = 0)
ORDER BY first_seen DESC
LIMIT $limit;
