UPDATE ads
SET title = $title,
    company = $company,
    location = $location,
    description = $description,
    deadline = $deadline,
    url = $url,
    apply_status = CASE WHEN apply_url IS $apply_url THEN apply_status END,
    apply_checked_at = CASE WHEN apply_url IS $apply_url THEN apply_checked_at END,
    apply_url = $apply_url,
    dedup_key = $dedup_key
WHERE id = $id;
