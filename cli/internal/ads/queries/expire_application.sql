UPDATE ads
SET apply_status = $status,
  apply_checked_at = $at,
  closed_at = COALESCE(closed_at, $at),
  closed_reason = COALESCE(closed_reason, 'filled')
WHERE id = $id;
