UPDATE ads
SET label = NULL,
  summary = NULL,
  requires_master = 0,
  is_programming_job = NULL,
  display_title = NULL,
  role_type = NULL,
  technologies = NULL,
  requirements = NULL,
  assessment = NULL,
  classified_at = NULL,
  label_attempts = 0,
  assessment_version = $version
WHERE active = 1
  AND assessment_version IS NOT $version
  AND (label IS NULL OR label = $error_label);
