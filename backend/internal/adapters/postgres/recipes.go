package postgres

import (
	"github.com/jackc/pgx/v5"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

func (t transaction) HasQuantities(id int64) (bool, error) {
	var used bool
	err := t.tx.QueryRow(t.ctx, "SELECT EXISTS(SELECT 1 FROM dish_ingredient WHERE ingredient_id=$1 AND quantity IS NOT NULL)", id).Scan(&used)
	return used, err
}
func (t transaction) SaveIngredient(id int64, in application.IngredientInput) (int64, error) {
	ctx, tx := t.ctx, t.tx
	var err error
	if id == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO ingredient(name,category_id,unit) VALUES($1,nullif($2::bigint,0),$3) RETURNING id`, in.Name, in.CategoryID, in.Unit).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE ingredient SET name=$2,category_id=nullif($3::bigint,0),unit=$4,version=version+1 WHERE id=$1`, id, in.Name, in.CategoryID, in.Unit)
	}
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM ingredient_allergen WHERE ingredient_id=$1", id); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO ingredient_allergen SELECT $1,unnest($2::bigint[])", id, in.AllergenIDs); err != nil {
		return 0, err
	}

	return id, nil
}

func (t transaction) SaveDirectory(table string, id int64, in application.DirectoryInput) (int64, error) {
	if table == "category" {
		var err error
		if id == 0 {
			err = t.tx.QueryRow(t.ctx, "INSERT INTO category(name) VALUES($1) RETURNING id", in.Name).Scan(&id)
		} else {
			_, err = t.tx.Exec(t.ctx, "UPDATE category SET name=$2,version=version+1 WHERE id=$1", id, in.Name)
		}
		return id, err
	}
	ctx, tx := t.ctx, t.tx
	target := pgx.Identifier{table}.Sanitize()
	var err error
	if id == 0 {
		err = tx.QueryRow(ctx, "INSERT INTO "+target+"(name,description) VALUES ($1,$2) RETURNING id", in.Name, in.Description).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, "UPDATE "+target+" SET name=$2,description=$3,version=version+1 WHERE id=$1", id, in.Name, in.Description)
	}
	return id, err
}

func (t transaction) WriteRecipe(id int64, lines []application.RecipeLine, bump bool) error {
	ctx, tx := t.ctx, t.tx
	ids := make([]int64, len(lines))
	amounts := make([]string, len(lines))
	for n, line := range lines {
		ids[n], amounts[n] = line.IngredientID, line.Quantity
	}
	rows, err := tx.Query(ctx, "SELECT id,version FROM ingredient WHERE id=ANY($1) ORDER BY id FOR SHARE", ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	current := map[int64]int{}
	for rows.Next() {
		var key int64
		var v int
		if err := rows.Scan(&key, &v); err != nil {
			return err
		}
		current[key] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var stale application.StaleIngredients
	for _, l := range lines {
		if current[l.IngredientID] != l.IngredientVersion {
			stale = append(stale, l.IngredientID)
		}
	}
	if len(stale) > 0 {
		return stale
	}
	// Do not invent quantities for previously imported ingredients.
	var missing bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM unnest($2::bigint[],$3::text[]) l(id,amount)
  WHERE amount='' AND NOT EXISTS (SELECT 1 FROM dish_ingredient WHERE dish_id=$1 AND ingredient_id=l.id AND quantity IS NULL))`, id, ids, amounts).Scan(&missing); err != nil {
		return err
	}
	if missing {
		return domain.Invalid("Укажите количество для каждого нового ингредиента")
	}
	if _, err := tx.Exec(ctx, "DELETE FROM dish_ingredient WHERE dish_id=$1", id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO dish_ingredient(dish_id,ingredient_id,quantity,position)
   SELECT $1,id,nullif(amount,'')::numeric,seq FROM unnest($2::bigint[],$3::text[]) WITH ORDINALITY AS l(id,amount,seq)`, id, ids, amounts); err != nil {
		return err
	}

	if bump {
		_, err = tx.Exec(ctx, "UPDATE dish SET version=version+1 WHERE id=$1", id)
	}
	return err
}

func (t transaction) Reserve(actor int64, key string, hash [32]byte) (int64, error) {
	ctx, tx := t.ctx, t.tx
	inserted, err := tx.Exec(ctx, "INSERT INTO dish_create_request(actor_id,request_key,request_hash) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", actor, key, hash[:])
	if err != nil || inserted.RowsAffected() != 0 {
		return 0, err
	}
	var matches bool
	var id int64
	if err := tx.QueryRow(ctx, "SELECT request_hash=$3,dish_id FROM dish_create_request WHERE actor_id=$1 AND request_key=$2", actor, key, hash[:]).Scan(&matches, &id); err != nil {
		return 0, err
	}
	if !matches {
		return 0, application.ErrKey
	}
	return id, nil
}

func (t transaction) Finish(actor int64, key string, id int64) error {
	_, err := t.tx.Exec(t.ctx, "UPDATE dish_create_request SET dish_id=$3 WHERE actor_id=$1 AND request_key=$2", actor, key, id)
	return err
}

func (t transaction) WriteDish(id int64, in application.DishInput) (int64, error) {
	ctx, tx := t.ctx, t.tx
	var err error
	args := []any{in.CategoryID, in.Name, in.Description, in.Price, in.Portion, in.Unit}
	if id == 0 {
		err = tx.QueryRow(ctx, `
				INSERT INTO dish(category_id,name,description,price,portion_value,portion_unit,visible)
				VALUES($1,$2,$3,$4::text::numeric,$5::text::numeric,$6,coalesce($7,true))
				RETURNING id`, append(args, in.Visible)...).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `
				UPDATE dish SET category_id=$1,name=$2,description=$3,price=$4::text::numeric,
					portion_value=$5::text::numeric,portion_unit=$6,visible=coalesce($8,visible),version=version+1
				WHERE id=$7 RETURNING id`, append(args, id, in.Visible)...).Scan(&id)
		if err != nil {
			return 0, err
		}
		_, err = tx.Exec(ctx, "DELETE FROM dish_alias WHERE dish_id=$1", id)
	}
	if err != nil {
		return 0, err
	}
	if len(in.Aliases) > 0 {
		if _, err := tx.Exec(ctx, "INSERT INTO dish_alias SELECT $1,unnest($2::text[])", id, in.Aliases); err != nil {
			return 0, err
		}
	}

	return id, nil
}

func (t transaction) Visibility(id int64, visible bool) error {
	_, err := t.tx.Exec(t.ctx, "UPDATE dish SET visible=$2,version=version+1 WHERE id=$1", id, visible)
	return err
}

func (t transaction) Photo(id int64, key *string) error {
	_, err := t.tx.Exec(t.ctx, "UPDATE dish SET image_key=$2,version=version+1 WHERE id=$1", id, key)
	return err
}
