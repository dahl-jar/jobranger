SELECT COALESCE(SUM(MIN(MAX(CAST(cost_usd AS REAL), 0), $maximum)), 0)
FROM usage_days
WHERE day >= $first AND day < $next;
