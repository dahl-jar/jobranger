UPDATE ads
SET active = 1, closed_at = NULL, closed_reason = NULL
WHERE active = 0
  AND id IN (SELECT value FROM json_each($listed));
