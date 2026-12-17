package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"review-breaker/backend/internal/domain"
)

var (
	ErrStale     = errors.New("stale version")
	ErrMissing   = errors.New("not found")
	ErrKey       = errors.New("idempotency key mismatch")
	ErrDuplicate = errors.New("duplicate")
	ErrLinked    = errors.New("reference conflict")
)

type StaleIngredients []int64

func (e StaleIngredients) Error() string {
	return "Справочник изменён. Проверьте ингредиенты и их количество."
}

type Category struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

type DishInput struct {
	CategoryID  int64        `json:"category_id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Recipe      []RecipeLine `json:"recipe,omitempty"`
	Price       string       `json:"price"`
	Portion     *string      `json:"portion"`
	Unit        *string      `json:"unit"`
	Aliases     []string     `json:"aliases"`
	Version     int          `json:"version"`
	Visible     *bool        `json:"visible,omitempty"`
}

type Dish struct {
	Ingredients *string `json:"ingredients"`
	DishInput
	ID            int64           `json:"id"`
	Photo         *string         `json:"photo"`
	AverageRating *float64        `json:"average_rating"`
	RatingCount   int64           `json:"rating_count"`
	ReviewExcerpt *string         `json:"review_excerpt"`
	Allergens     []string        `json:"allergens"`
	Opinions      json.RawMessage `json:"opinions"`
	MyReviewState *string         `json:"my_review_state,omitempty"`
}

var priceFormat = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)
var portionFormat = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,2})?$`)

func (in *DishInput) validate() string {
	in.Name = strings.TrimSpace(in.Name)
	if in.CategoryID <= 0 || !domain.ValidText(in.Name, 120) {
		return "Укажите категорию и название блюда"
	}
	if len(in.Description) > 6000 || strings.ContainsRune(in.Description, 0) {
		return "Проверьте описание блюда"
	}
	if !priceFormat.MatchString(in.Price) {
		return "Укажите неотрицательную цену с точностью до двух знаков"
	}
	if (in.Portion == nil) != (in.Unit == nil) {
		return "Укажите размер и единицу порции вместе"
	}
	if in.Portion != nil {
		amount, _ := strconv.ParseFloat(*in.Portion, 64)
		if !portionFormat.MatchString(*in.Portion) || amount <= 0 || (*in.Unit != "g" && *in.Unit != "ml") {
			return "Укажите положительный размер порции в граммах или миллилитрах"
		}
	}
	if len(in.Aliases) > 20 {
		return "Допускается до 20 вариантов названия"
	}
	for i, alias := range in.Aliases {
		in.Aliases[i] = strings.ToLower(strings.TrimSpace(alias))
		if !domain.ValidText(in.Aliases[i], 120) {
			return "Проверьте варианты названия"
		}
	}
	slices.Sort(in.Aliases)
	in.Aliases = slices.Compact(in.Aliases)
	return ""
}

type CatalogTx interface {
	History
	SaveDirectory(string, int64, DirectoryInput) (int64, error)
	HasQuantities(int64) (bool, error)
	SaveIngredient(int64, IngredientInput) (int64, error)
	WriteRecipe(int64, []RecipeLine, bool) error
	Reserve(int64, string, [32]byte) (int64, error)
	WriteDish(int64, DishInput) (int64, error)
	Finish(int64, string, int64) error
	Visibility(int64, bool) error
	Photo(int64, *string) error
}

type CatalogStore interface {
	InCatalog(context.Context, func(CatalogTx) error) error
}

type Catalog struct {
	Store CatalogStore
	Files Photos
}

func (s Catalog) change(ctx context.Context, actor int64, table string, id int64, version int, remove bool, write func(CatalogTx, map[string]string) (int64, error)) (int64, error) {
	var previous string
	err := s.Store.InCatalog(ctx, func(tx CatalogTx) error {
		var before map[string]string
		var err error
		if id != 0 {
			before, err = tx.Lock(table, id, version)
			if err != nil {
				return err
			}
			if remove {
				if table == "dish" {
					previous = before["image_key"]
				}
				return tx.Delete(actor, table, id, before)
			}
		}
		id, err = write(tx, before)
		if err != nil {
			return err
		}
		if table == "dish" {
			return tx.Audit(actor, "dish.recipe", table, id, before)
		}
		return audit(tx, actor, table, id, before)
	})
	if err == nil && previous != "" {
		s.Files.Remove(previous)
	}
	return id, err
}

func (s Catalog) DeleteEntry(ctx context.Context, actor int64, table string, id int64, version int) error {
	if id < 1 || (table != "dish" && table != "category") {
		return ErrMissing
	}
	_, err := s.change(ctx, actor, table, id, version, true, nil)
	return err
}
func (s Catalog) Directory(ctx context.Context, actor int64, table string, id int64, in DirectoryInput, remove bool) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	switch table {
	case "allergen", "ingredient_category", "quality_category", "category":
	default:
		return 0, ErrMissing
	}
	limit := 100
	if table == "category" {
		limit = 80
	}
	if !remove && (!validFields(in.Name, in.Description) || !domain.ValidText(in.Name, limit)) {
		return 0, domain.Invalid("Проверьте название и описание")
	}
	return s.change(ctx, actor, table, id, in.Version, remove, func(tx CatalogTx, _ map[string]string) (int64, error) { return tx.SaveDirectory(table, id, in) })
}

func (s Catalog) Ingredient(ctx context.Context, actor, id int64, in IngredientInput, remove bool) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !remove && (!domain.ValidText(in.Name, 120) || strings.ContainsAny(in.Name, ",;\r\n\t") || in.CategoryID < 0 || in.Unit != "g" && in.Unit != "ml" && in.Unit != "pcs" || in.AllergenIDs == nil) {
		return 0, domain.Invalid("Проверьте продукт, единицу и список аллергенов")
	}
	return s.change(ctx, actor, "ingredient", id, in.Version, remove, func(tx CatalogTx, before map[string]string) (int64, error) {
		if id != 0 && before["unit"] != in.Unit {
			used, err := tx.HasQuantities(id)
			if err != nil {
				return 0, err
			}
			if used {
				return 0, domain.Invalid("Единица уже используется в рецептуре с количеством. Сначала уберите ингредиент из неё.")
			}
		}
		return tx.SaveIngredient(id, in)
	})
}

func checkRecipe(lines []RecipeLine) error {
	if lines == nil {
		return domain.Invalid("Передайте список ингредиентов")
	}
	seen := map[int64]bool{}
	for _, line := range lines {
		if line.IngredientID <= 0 || line.IngredientVersion < 1 || seen[line.IngredientID] {
			return domain.Invalid("Выберите разные ингредиенты с актуальными версиями")
		}
		seen[line.IngredientID] = true
		if line.Quantity != "" && !domain.ValidQuantity(line.Quantity) {
			return domain.Invalid("Количество должно быть положительным, до трёх знаков после запятой")
		}
	}
	return nil
}

func (s Catalog) Recipe(ctx context.Context, actor, id int64, in RecipeInput, _ bool) (int64, error) {
	if err := checkRecipe(in.Recipe); err != nil {
		return 0, err
	}
	return s.change(ctx, actor, "dish", id, in.Version, false, func(tx CatalogTx, _ map[string]string) (int64, error) { return id, tx.WriteRecipe(id, in.Recipe, true) })
}

func (s Catalog) SaveDish(ctx context.Context, actor, id int64, in DishInput, key string) (int64, error) {
	if msg := in.validate(); msg != "" {
		return 0, domain.Invalid(msg)
	}
	if in.Recipe != nil {
		if err := checkRecipe(in.Recipe); err != nil {
			return 0, err
		}
	}

	var hash [sha256.Size]byte
	if key != "" {
		canonical, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		hash = sha256.Sum256(canonical)
	}

	err := s.Store.InCatalog(ctx, func(tx CatalogTx) error {
		if key != "" {
			existing, err := tx.Reserve(actor, key, hash)
			if err != nil || existing != 0 {
				id = existing
				return err
			}
		}

		var before map[string]string
		var err error
		if id != 0 {
			before, err = tx.Lock("dish", id, in.Version)
			if err != nil {
				return err
			}
		}
		id, err = tx.WriteDish(id, in)
		if err != nil {
			return err
		}
		if in.Recipe != nil {
			if err = tx.WriteRecipe(id, in.Recipe, false); err != nil {
				return err
			}
		}
		if err = audit(tx, actor, "dish", id, before); err != nil {
			return err
		}
		if key == "" {
			return nil
		}
		return tx.Finish(actor, key, id)
	})
	return id, err
}

func (s Catalog) SetVisibility(ctx context.Context, actor, id int64, v int, visible bool) error {
	return s.Store.InCatalog(ctx, func(tx CatalogTx) error {
		before, err := tx.Lock("dish", id, v)
		if err != nil {
			return err
		}
		if err = tx.Visibility(id, visible); err != nil {
			return err
		}
		return tx.Audit(actor, "dish.visibility", "dish", id, before)
	})
}
