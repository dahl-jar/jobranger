INSERT INTO usage_days (day, calls, input_tokens, output_tokens, cost_usd, ads_read, ads_checked)
VALUES ($day, $calls, $input, $output, $cost, $read, $assessed)
ON CONFLICT(day) DO UPDATE SET
    calls = calls + excluded.calls,
    input_tokens = input_tokens + excluded.input_tokens,
    output_tokens = output_tokens + excluded.output_tokens,
    cost_usd = cost_usd + excluded.cost_usd,
    ads_read = ads_read + excluded.ads_read,
    ads_checked = ads_checked + excluded.ads_checked;
