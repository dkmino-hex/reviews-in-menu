package application

import (
	"context"
	"strconv"
	"strings"

	"review-breaker/backend/internal/domain"
)

type DirectoryInput struct {
	Version           int
	Name, Description string
}

type IngredientInput struct {
	Version     int
	Name, Unit  string
	CategoryID  int64   `json:"category_id"`
	AllergenIDs []int64 `json:"allergen_ids"`
}

type RecipeLine struct {
	IngredientID      int64  `json:"ingredient_id"`
	IngredientVersion int    `json:"ingredient_version"`
	Quantity          string `json:"quantity"`
}

type RecipeInput struct {
	Version int
	Recipe  []RecipeLine
}

type Link struct {
	ID             int64
	ContentVersion int `json:"content_version"`
}

type IssueInput struct {
	DirectoryInput
	DishID           int64 `json:"dish_id"`
	CategoryID       int64 `json:"category_id"`
	Status, Priority string
	Attach           []Link
	Detach           []int64
}

type ActionInput struct {
	Version                        int
	IssueID                        int64 `json:"issue_id"`
	Name, Deadline, Status, Result string
}

type History interface {
	Lock(string, int64, int) (map[string]string, error)
	Audit(int64, string, string, int64, map[string]string) error
	Delete(int64, string, int64, map[string]string) error
}

type QualityTx interface {
	History
	LockParent(actionID, issueID int64) (string, error)
	IssueState(int64) (domain.IssueState, error)
	SaveIssue(int64, IssueInput) (int64, error)
	SaveAction(int64, int64, ActionInput) (int64, error)
}

type QualityStore interface {
	InQuality(context.Context, func(QualityTx) error) error
}

type Quality struct{ Store QualityStore }

func (s Quality) Action(ctx context.Context, actor, id int64, in ActionInput, remove bool) (int64, error) {
	if !remove && in.IssueID <= 0 {
		return 0, domain.Invalid("Проверьте выбранную проблему")
	}
	err := s.Store.InQuality(ctx, func(tx QualityTx) error {
		status, err := tx.LockParent(id, in.IssueID)
		if err != nil {
			return err
		}
		var before map[string]string
		if id != 0 {
			before, err = tx.Lock("quality_action", id, in.Version)
			if err != nil {
				return err
			}
			if before["status"] == "done" {
				return domain.ErrArchived
			}
			if remove {
				return tx.Delete(actor, "quality_action", id, before)
			}
			if before["issue_id"] != strconv.FormatInt(in.IssueID, 10) {
				return domain.Invalid("Проверьте выбранную проблему")
			}
		}
		in.Name = strings.TrimSpace(in.Name)
		in.Result = strings.TrimSpace(in.Result)
		if !validFields(in.Name, in.Result) {
			return domain.Invalid("Проверьте название и результат")
		}
		if err := domain.CheckAction(in.Status, in.Deadline, in.Result, status); err != nil {
			return err
		}
		id, err = tx.SaveAction(actor, id, in)
		if err != nil {
			return err
		}
		return audit(tx, actor, "quality_action", id, before)
	})
	return id, err
}

func (s Quality) Issue(ctx context.Context, actor, id int64, in IssueInput, remove bool) (int64, error) {
	err := s.Store.InQuality(ctx, func(tx QualityTx) error {
		var before map[string]string
		var err error
		if id != 0 {
			before, err = tx.Lock("quality_issue", id, in.Version)
			if err != nil {
				return err
			}
			if remove {
				return tx.Delete(actor, "quality_issue", id, before)
			}
			state, err := tx.IssueState(id)
			if err != nil {
				return err
			}
			if err = state.Check(in.DishID, in.Status); err != nil {
				return err
			}
		}
		in.Name = strings.TrimSpace(in.Name)
		in.Description = strings.TrimSpace(in.Description)
		if in.CategoryID <= 0 || in.DishID <= 0 || !validFields(in.Name, in.Description) {
			return domain.Invalid("Проверьте название, описание, блюдо и категорию")
		}
		seen := map[int64]bool{}
		for _, link := range in.Attach {
			if link.ID <= 0 || link.ContentVersion < 1 || seen[link.ID] {
				return domain.Invalid("Проверьте выбранные отзывы")
			}
			seen[link.ID] = true
		}
		for _, v := range in.Detach {
			if v <= 0 || seen[v] {
				return domain.Invalid("Проверьте список отвязанных отзывов")
			}
			seen[v] = true
		}
		id, err = tx.SaveIssue(id, in)
		if err != nil {
			return err
		}
		return audit(tx, actor, "quality_issue", id, before)
	})
	return id, err
}

func audit(tx History, actor int64, table string, id int64, before map[string]string) error {
	action := table + ".create"
	if before != nil {
		action = table + ".update"
	}
	return tx.Audit(actor, action, table, id, before)
}

func validFields(name, description string) bool {
	return domain.ValidText(name, 120) && len(description) <= 6000 && !strings.ContainsRune(description, 0)
}
