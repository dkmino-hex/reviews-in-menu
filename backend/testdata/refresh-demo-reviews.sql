WITH demo_authors AS (
    SELECT u.id, n
    FROM app_user u JOIN generate_series(1,14) n ON u.login='vkr_demo_review_'||n
    WHERE u.role='visitor' AND u.blocked
      AND u.display_name='Учебный посетитель '||n
      AND u.password_hash=decode(repeat('00',48),'hex')
)
UPDATE review r
SET created_at=now()-make_interval(days => (ARRAY[1,2,4,7,10,14,18,23,29,35,56,83,4,6])[a.n])
FROM demo_authors a
WHERE r.author_id=a.id AND r.publication_state IN ('published','hidden');
