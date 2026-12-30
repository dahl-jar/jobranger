UPDATE ads
SET label = $label,
  summary = $summary,
  requires_master = $requires_master,
  is_programming_job = $is_programming_job,
  display_title = $display_title,
  role_type = $role_type,
  technologies = $technologies,
  requirements = $requirements,
  assessment = $assessment,
  label_attempts = 0,
  assessment_version = $version,
  classified_at = $at,
  first_classified_at = COALESCE(first_classified_at, $at)
WHERE id = $id;
