DO $$
DECLARE bad text;
BEGIN
    SELECT string_agg(d.id::text, ', ') INTO bad FROM dish d
    WHERE d.ingredient_names
       IS DISTINCT FROM ARRAY(SELECT lower(i.name) FROM dish_ingredient di JOIN ingredient i ON i.id=di.ingredient_id
                WHERE di.dish_id=d.id ORDER BY di.position)
       OR EXISTS (SELECT FROM dish_ingredient di JOIN ingredient i ON i.id=di.ingredient_id
                WHERE di.dish_id=d.id AND char_length(i.name)>120);
    IF bad IS NOT NULL THEN
        RAISE EXCEPTION 'Проверьте порядок, длину названий и состав блюд с ID % перед переносом', bad;
    END IF;
END $$;

ALTER TABLE ingredient ADD CONSTRAINT ingredient_length CHECK(char_length(name)<=120);
DROP TRIGGER dish_import ON dish;
DROP FUNCTION import_dish_ingredients();
ALTER TABLE dish DROP COLUMN ingredient_names;
ALTER TABLE dish DROP COLUMN ingredients;
