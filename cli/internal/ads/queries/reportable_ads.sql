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
  AND reported_at IS NULL
  AND (apply_status IS NULL OR apply_status != 'expired')
  AND (deadline IS NULL OR date(deadline) IS NULL OR date(deadline) >= date($as_of))
ORDER BY id;
