UPDATE ads
SET label = $label,
  is_programming_job = 0,
  assessment = NULL,
  classified_at = NULL,
  assessment_version = $version
WHERE id = $id;
