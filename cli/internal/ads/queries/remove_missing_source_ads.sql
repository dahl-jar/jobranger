UPDATE ads
SET active = 0,
  closed_at = COALESCE(closed_at, $now),
  closed_reason = COALESCE(closed_reason, 'removed')
WHERE source = $source AND active = 1
  AND id NOT IN (SELECT value FROM json_each($listed));
