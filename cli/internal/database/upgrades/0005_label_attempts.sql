UPDATE ads SET label_attempts = 0 WHERE label IS NOT NULL AND label <> 'error';
