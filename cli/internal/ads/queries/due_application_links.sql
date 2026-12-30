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
  AND apply_url IS NOT NULL
  AND (apply_checked_at IS NULL OR apply_checked_at < $recheck_before)
  AND (apply_status IS NULL OR apply_status NOT IN ('expired', 'skipped'))
  AND (deadline IS NULL OR date(deadline) IS NULL OR date(deadline) >= date($as_of))
  AND is_programming_job = 1
  AND (label IS NULL OR label IN (SELECT value FROM json_each($target_labels)))
  AND role_type IN (SELECT value FROM json_each($target_roles))
  AND ($hide_masters = 0 OR requires_master = 0)
ORDER BY apply_checked_at IS NOT NULL, first_seen DESC
LIMIT $limit;
