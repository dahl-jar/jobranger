SELECT MIN(MAX(CAST(cost_usd AS REAL), 0), $maximum),
       MAX(CAST(ads_checked AS INTEGER), 0)
FROM usage_days
WHERE day IN (SELECT value FROM json_each($days))
ORDER BY day;
