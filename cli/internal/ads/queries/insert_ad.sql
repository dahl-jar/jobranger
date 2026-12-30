INSERT INTO ads (
  id, source, source_id, title, company, location, published, deadline, url,
  description, label, summary, requires_master, is_programming_job, display_title,
  role_type, technologies, requirements, assessment, apply_url, apply_status,
  apply_checked_at, republished, assessment_version, dedup_key, first_seen
) VALUES (
  $id, $source, $source_id, $title, $company, $location, $published, $deadline, $url,
  $description, $label, $summary, $requires_master, $is_programming_job, $display_title,
  $role_type, $technologies, $requirements, $assessment, $apply_url, $apply_status,
  $apply_checked_at, $republished, $assessment_version, $dedup_key, $first_seen
)
ON CONFLICT (source, source_id) DO NOTHING;
