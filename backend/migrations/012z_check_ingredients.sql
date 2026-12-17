-- Run before the first import, including installations that already have 012.
DO $$
DECLARE bad text;
BEGIN
    IF EXISTS (SELECT 1 FROM schema_migration WHERE name='013_recipes.sql') THEN RETURN; END IF;
    WITH checks AS (
        SELECT id, CASE
            WHEN EXISTS (SELECT FROM unnest(ingredient_names) part WHERE char_length(part)>120)
                THEN 'название длиннее 120 символов'
            WHEN ''=ANY(ingredient_names) OR ingredients ~ '[,;][[:space:]]*[,;]'
                THEN 'пустая позиция'
            WHEN cardinality(ingredient_names)<>(SELECT count(DISTINCT part) FROM unnest(ingredient_names) part)
                THEN 'повтор продукта'
        END AS reason FROM dish
    )
    SELECT string_agg(format('%s (%s)',id,reason), ', ' ORDER BY id) INTO bad
    FROM checks WHERE reason IS NOT NULL;
    IF bad IS NOT NULL THEN
        RAISE EXCEPTION 'Проверьте состав блюд с ID % перед импортом', bad;
    END IF;
END $$;
