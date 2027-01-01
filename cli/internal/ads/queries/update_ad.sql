UPDATE ads
SET title = $title,
    company = $company,
    location = $location,
    description = $description,
    closed_at = CASE
        WHEN closed_reason = 'deadline' AND deadline IS NOT $deadline THEN NULL
        WHEN closed_reason = 'filled' AND apply_url IS NOT $apply_url THEN NULL
        ELSE closed_at END,
    closed_reason = CASE
        WHEN closed_reason = 'deadline' AND deadline IS NOT $deadline THEN NULL
        WHEN closed_reason = 'filled' AND apply_url IS NOT $apply_url THEN NULL
        ELSE closed_reason END,
    deadline = $deadline,
    url = $url,
    apply_status = CASE WHEN apply_url IS $apply_url THEN apply_status END,
    apply_checked_at = CASE WHEN apply_url IS $apply_url THEN apply_checked_at END,
    apply_url = $apply_url,
    dedup_key = $dedup_key
WHERE id = $id;
