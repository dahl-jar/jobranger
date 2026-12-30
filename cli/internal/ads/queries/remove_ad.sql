UPDATE ads
SET active = 0,
  closed_at = COALESCE(closed_at, $now),
  closed_reason = COALESCE(closed_reason, 'removed')
WHERE id = $id AND active = 1;
