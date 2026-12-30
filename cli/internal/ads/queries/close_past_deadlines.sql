UPDATE ads
SET closed_at = $as_of, closed_reason = 'deadline'
WHERE active = 1 AND closed_at IS NULL
  AND deadline IS NOT NULL AND date(deadline) IS NOT NULL
  AND date(deadline) < date($as_of);
