UPDATE ads
SET active = 0,
  closed_at = COALESCE(closed_at, $now),
  closed_reason = COALESCE(closed_reason, 'removed')
WHERE source = 'finn' AND active = 1
  AND (category_listed = 1 OR ($window IS NOT NULL AND published >= $window))
  AND id NOT IN (SELECT value FROM json_each($listed));
