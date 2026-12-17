package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

const opinionPeriod = `created_at >= (((now() AT TIME ZONE 'Europe/Moscow')::date-29)::timestamp AT TIME ZONE 'Europe/Moscow')
    AND created_at <= now()`

const dishColumns = `d.id,d.category_id,d.name,d.description,coalesce((SELECT ingredients FROM recipe_summary WHERE dish_id=d.id),''),d.price::text,d.portion_value::text,d.portion_unit,d.image_key,
    ARRAY(SELECT alias FROM dish_alias WHERE dish_id=d.id ORDER BY alias),
    ratings.average, ratings.count,
    (SELECT CASE WHEN char_length(r.body)>160 THEN left(r.body,160)||'…' ELSE r.body END
     FROM review r WHERE r.dish_id=d.id AND r.publication_state='published' AND r.body<>''
     ORDER BY r.created_at DESC,r.id DESC LIMIT 1),
    json_build_object(
        'sample', (SELECT count(*) FROM published_review_sentiment WHERE dish_id=d.id AND ` + opinionPeriod + `),
        'tones', (SELECT coalesce(json_object_agg(tone,n),'{}'::json) FROM (
            SELECT tone,count(*) AS n FROM published_review_sentiment WHERE dish_id=d.id AND ` + opinionPeriod + `
            GROUP BY tone
        ) counts),
        'highlights', (SELECT coalesce(json_agg(p ORDER BY p.count DESC,p.label,p.tone),'[]'::json) FROM (
            SELECT label,tone,count(DISTINCT author_id) AS count FROM published_review_opinion
            WHERE dish_id=d.id AND ` + opinionPeriod + `
              AND (NOT demo OR NOT EXISTS (SELECT 1 FROM published_review_opinion
                  WHERE dish_id=d.id AND NOT demo AND ` + opinionPeriod + `))
            GROUP BY label,tone HAVING bool_and(demo) OR count(DISTINCT author_id)>=2
            ORDER BY count DESC,label,tone LIMIT 3
        ) p)
    ), d.version, d.visible, ARRAY(SELECT name FROM dish_allergen WHERE dish_id=d.id ORDER BY name)`

const dishSource = ` FROM dish d CROSS JOIN LATERAL (
    SELECT avg(r.rating)::float8 AS average, count(*) AS count
    FROM review r WHERE r.dish_id=d.id AND r.publication_state='published'
) ratings`

func readDish(row pgx.CollectableRow) (application.Dish, error) {
	var d application.Dish
	err := row.Scan(&d.ID, &d.CategoryID, &d.Name, &d.Description, &d.Ingredients, &d.Price, &d.Portion, &d.Unit, &d.Photo, &d.Aliases, &d.AverageRating, &d.RatingCount, &d.ReviewExcerpt, &d.Opinions, &d.Version, &d.Visible, &d.Allergens, &d.MyReviewState)
	if d.Photo != nil {
		*d.Photo = "/api/v1/photos/" + *d.Photo
	}
	return d, err
}

func (s *Store) Categories(ctx context.Context) ([]application.Category, error) {
	rows, err := s.db.Query(ctx, "SELECT id,name,version FROM category ORDER BY name,id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[application.Category])
}

const ingredientOptions = "SELECT DISTINCT i.id,i.name FROM ingredient i JOIN dish_ingredient l ON i.id=l.ingredient_id JOIN dish d ON d.id=l.dish_id WHERE d.visible"
const allergenOptions = "SELECT DISTINCT a.id,a.name FROM dish_allergen a JOIN dish d ON d.id=a.dish_id WHERE d.visible"

func (s *Store) Options(ctx context.Context, allergens bool) (json.RawMessage, error) {
	q := ingredientOptions
	if allergens {
		q = allergenOptions
	}
	return s.raw(ctx, "SELECT coalesce(json_agg(t ORDER BY name,id),'[]') FROM ("+q+") t")
}

func (s *Store) Menu(ctx context.Context, f application.MenuFilter) ([]application.Dish, error) {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	for _, opt := range []struct {
		q     string
		ids   *[]int64
		names []string
	}{{ingredientOptions, &f.Ingredients, f.Exclude}, {allergenOptions, &f.Allergens, f.Avoid}} {
		if len(*opt.ids)+len(opt.names) == 0 {
			continue
		}
		var valid bool
		err = tx.QueryRow(ctx, `WITH options AS (`+opt.q+`)
 SELECT NOT EXISTS(SELECT FROM unnest($1::bigint[]) i WHERE NOT EXISTS(SELECT FROM options WHERE id=i))
 AND NOT EXISTS(SELECT FROM unnest($2::text[]) n WHERE NOT EXISTS(SELECT FROM options WHERE lower(name)=lower(n))),
 ARRAY(SELECT id FROM options WHERE id=ANY($1) OR lower(name) IN (SELECT lower(n) FROM unnest($2) n))`, *opt.ids, opt.names).Scan(&valid, opt.ids)
		if err != nil {
			return nil, err
		}
		if !valid {
			return nil, domain.Invalid("Фильтр устарел. Обновите список ингредиентов и аллергенов.")
		}
	}
	rows, err := tx.Query(ctx, "SELECT "+dishColumns+", NULL::text"+dishSource+`
        WHERE ($1::bigint=0 OR d.category_id=$1)
          AND (strpos(lower(d.name),lower($2))>0 OR EXISTS (
              SELECT 1 FROM dish_alias WHERE dish_id=d.id AND strpos(lower(alias),lower($2))>0))
        AND ($4 OR d.visible)
        AND ($5='' OR d.visible=($5='visible'))
        AND NOT (EXISTS(SELECT FROM dish_ingredient WHERE dish_id=d.id AND ingredient_id=ANY($6::bigint[])))
        AND NOT EXISTS(SELECT 1 FROM dish_allergen a WHERE a.dish_id=d.id AND a.id=ANY($7::bigint[]))
        ORDER BY d.name,d.id LIMIT 21 OFFSET $3`, f.Category, f.Search, (f.Page-1)*20, f.Admin, f.Visibility, f.Ingredients, f.Allergens)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, readDish)
}

func (s *Store) Dish(ctx context.Context, id int64, hash []byte, admin bool) (application.Dish, error) {
	rows, err := s.db.Query(ctx, "SELECT "+dishColumns+`, (
        SELECT r.publication_state FROM review r
        JOIN app_session s ON s.user_id=r.author_id
        JOIN app_user u ON u.id=s.user_id
        WHERE r.dish_id=d.id AND r.publication_state IN ('pending','published','hidden','removed')
          AND s.token_hash=$2 AND s.expires_at>now() AND NOT u.blocked
    )`+dishSource+" WHERE d.id=$1 AND ($3 OR d.visible)", id, hash, admin)
	if err != nil {
		return application.Dish{}, err
	}
	d, err := pgx.CollectOneRow(rows, readDish)
	return d, translate(err)
}

func (s *Store) raw(ctx context.Context, q string, args ...any) (json.RawMessage, error) {
	var result json.RawMessage
	err := s.db.QueryRow(ctx, q, args...).Scan(&result)
	return result, translate(err)
}

func (s *Store) List(ctx context.Context, key string, p application.Query) (json.RawMessage, error) {
	if p.ID > 0 {
		switch key {
		case "ingredients":
			return s.raw(ctx, `SELECT to_jsonb(i)||jsonb_build_object('allergen_ids',ARRAY(SELECT allergen_id FROM ingredient_allergen WHERE ingredient_id=i.id ORDER BY allergen_id),
 'dishes',ARRAY(SELECT d.name FROM dish_ingredient di JOIN dish d ON d.id=di.dish_id WHERE di.ingredient_id=i.id ORDER BY d.name)) FROM ingredient i WHERE id=$1`, p.ID)
		case "ingredient-categories", "quality-categories", "allergens", "quality-actions":
			table := map[string]string{"ingredient-categories": "ingredient_category", "quality-categories": "quality_category", "allergens": "allergen", "quality-actions": "quality_action"}[key]
			return s.raw(ctx, "SELECT to_jsonb(t) FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE id=$1", p.ID)
		}
	}
	switch key {
	case "quality":
		return s.raw(ctx, `SELECT json_build_object('categories',ARRAY(SELECT c FROM quality_category c ORDER BY name),'dishes',ARRAY(SELECT json_build_object('id',id,'name',name) FROM dish ORDER BY name,id))`)
	case "quality-issues":
		if p.ID > 0 {
			return s.raw(ctx, issueDetail, p.ID)
		}
		return s.raw(ctx, issuesPage, p.Status, p.Offset, p.Search)
	case "quality-actions":
		return s.raw(ctx, actionsPage, p.View, p.Offset)
	case "recipes":
		return s.raw(ctx, `SELECT json_build_object('categories',ARRAY(SELECT c FROM ingredient_category c ORDER BY name),'allergens',ARRAY(SELECT a FROM allergen a ORDER BY name))`)
	case "recipe":
		return s.raw(ctx, `SELECT json_build_object('id',d.id,'name',d.name,'version',d.version,'visible',d.visible,
 'recipe',ARRAY(SELECT json_build_object('ingredient_id',di.ingredient_id,'ingredient_version',i.version,'name',i.name,'unit',i.unit,
 'allergen_ids',ARRAY(SELECT allergen_id FROM ingredient_allergen WHERE ingredient_id=i.id ORDER BY allergen_id),'quantity',coalesce(trim_scale(di.quantity)::text,''))
 FROM dish_ingredient di JOIN ingredient i ON di.ingredient_id=i.id WHERE di.dish_id=d.id ORDER BY di.position))
 FROM dish d WHERE d.id=$1`, p.ID)
	case "ingredients":
		return s.raw(ctx, `WITH page AS (SELECT i.*,ARRAY(SELECT allergen_id FROM ingredient_allergen WHERE ingredient_id=i.id ORDER BY allergen_id) AS allergen_ids
 FROM ingredient i WHERE strpos(lower(name),lower($1))>0 ORDER BY name,id LIMIT 21 OFFSET $2)
 SELECT json_build_object('items',ARRAY(SELECT p FROM page p ORDER BY name,id LIMIT 20),'has_more',(SELECT count(*)>20 FROM page))`, p.Search, p.Offset)
	}
	return nil, application.ErrMissing
}

func translate(err error) error {
	var pg *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrMissing
	}
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return application.ErrDuplicate
		case "23503":
			return application.ErrLinked
		case "23514":
			return domain.Invalid("Проверьте значения полей")
		case "40001", "40P01":
			return application.ErrStale
		}
	}
	return err
}
