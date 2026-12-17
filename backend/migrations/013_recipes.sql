CREATE TABLE ingredient_category (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    description text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX ingredient_category_name ON ingredient_category(lower(name));

CREATE TABLE allergen (LIKE ingredient_category INCLUDING ALL);
CREATE TABLE ingredient (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> '' AND name !~ '[,;[:cntrl:]]'),
    category_id bigint REFERENCES ingredient_category(id),
    unit text NOT NULL DEFAULT 'g' CHECK (unit IN ('g','ml','pcs')),
    version integer NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX ingredient_name ON ingredient(lower(name));
CREATE TABLE ingredient_allergen (
    ingredient_id bigint NOT NULL REFERENCES ingredient(id) ON DELETE CASCADE,
    allergen_id bigint NOT NULL REFERENCES allergen(id),
    PRIMARY KEY (ingredient_id,allergen_id)
);
CREATE TABLE dish_ingredient (
    dish_id bigint NOT NULL REFERENCES dish(id) ON DELETE CASCADE,
    ingredient_id bigint NOT NULL REFERENCES ingredient(id),
    position integer NOT NULL CHECK (position > 0),
    quantity numeric(9,3) CHECK (quantity > 0 AND quantity <> 'NaN'),
    PRIMARY KEY (dish_id,ingredient_id)
);
CREATE INDEX recipe_ingredient ON dish_ingredient(ingredient_id);
CREATE VIEW recipe_summary AS
    SELECT di.dish_id,string_agg(i.name,', ' ORDER BY di.position) AS ingredients,
           string_agg(i.name || coalesce(' ' || trim_scale(di.quantity)::text ||
              CASE i.unit WHEN 'g' THEN ' г' WHEN 'ml' THEN ' мл' ELSE ' шт.' END,''),', ' ORDER BY di.position) AS recipe
    FROM dish_ingredient di JOIN ingredient i ON i.id=di.ingredient_id GROUP BY di.dish_id;
CREATE VIEW dish_allergen AS
    SELECT DISTINCT di.dish_id,a.id,a.name
    FROM dish_ingredient di JOIN ingredient_allergen ia USING (ingredient_id)
    JOIN allergen a ON a.id=ia.allergen_id;

-- Older clients and SQL fixtures still send a delimited list. Keep known quantities on reordering.
CREATE FUNCTION import_dish_ingredients() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.ingredients = coalesce((SELECT ingredients FROM recipe_summary WHERE dish_id=NEW.id),'') THEN
        RETURN NEW;
    END IF;
    INSERT INTO ingredient(name)
    SELECT btrim(part) FROM regexp_split_to_table(NEW.ingredients,'[,;[:cntrl:]]+') part
    WHERE btrim(part)<>'' ON CONFLICT DO NOTHING;

    DELETE FROM dish_ingredient di USING ingredient i
    WHERE di.dish_id=NEW.id AND di.ingredient_id=i.id AND NOT (lower(i.name)=ANY(NEW.ingredient_names));
    INSERT INTO dish_ingredient(dish_id,ingredient_id,position)
    SELECT NEW.id,i.id,min(seq) FROM unnest(NEW.ingredient_names) WITH ORDINALITY AS parts(part,seq)
    JOIN ingredient i ON lower(i.name)=part GROUP BY i.id
    ON CONFLICT (dish_id,ingredient_id) DO UPDATE SET position=excluded.position;
    RETURN NEW;
END $$;
CREATE TRIGGER dish_import AFTER INSERT OR UPDATE OF ingredients ON dish
    FOR EACH ROW EXECUTE FUNCTION import_dish_ingredients();
UPDATE dish SET ingredients=ingredients WHERE ingredients<>'';
