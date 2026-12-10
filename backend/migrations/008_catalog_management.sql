ALTER TABLE dish ADD COLUMN visible boolean NOT NULL DEFAULT true;
ALTER TABLE dish ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE category ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE app_user ADD COLUMN version integer NOT NULL DEFAULT 1;

ALTER TABLE dish ADD COLUMN ingredient_names text[] GENERATED ALWAYS AS
    (CASE WHEN btrim(ingredients)='' THEN '{}'::text[]
     ELSE regexp_split_to_array(lower(btrim(ingredients)), '[[:space:]]*[,;[:cntrl:]]+[[:space:]]*') END) STORED;
