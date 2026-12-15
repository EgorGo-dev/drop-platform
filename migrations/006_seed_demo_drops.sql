INSERT INTO drops (title, description, code_prefix, total_count, remaining_count, tags, starts_at, ends_at)
SELECT 'Скидка 50% на Steam', 'Лимитированная раздача промокодов для геймеров', 'STEAM', 100, 100, ARRAY['steam','games'], NOW() - INTERVAL '1 hour', NOW() + INTERVAL '5 days'
WHERE NOT EXISTS (SELECT 1 FROM drops WHERE title = 'Скидка 50% на Steam');

INSERT INTO drops (title, description, code_prefix, total_count, remaining_count, tags, starts_at, ends_at)
SELECT 'Яндекс Плюс на 3 месяца', 'Бесплатная подписка для первых 50 участников', 'PLUS', 50, 50, ARRAY['music','kino'], NOW() - INTERVAL '1 hour', NOW() + INTERVAL '7 days'
WHERE NOT EXISTS (SELECT 1 FROM drops WHERE title = 'Яндекс Плюс на 3 месяца');

SELECT setval(pg_get_serial_sequence('drops', 'id'), COALESCE((SELECT MAX(id) FROM drops), 1), true);