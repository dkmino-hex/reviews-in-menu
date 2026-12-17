package application

import (
	"context"
	"encoding/json"
)

type MenuFilter struct {
	Admin                  bool
	Category               int64
	Search, Visibility     string
	Page                   int
	Ingredients, Allergens []int64
	Exclude, Avoid         []string
}

type Query struct {
	ID                   int64
	Offset               int
	Search, Status, View string
}

type MenuReader interface {
	Categories(context.Context) ([]Category, error)
	Options(context.Context, bool) (json.RawMessage, error)
	Menu(context.Context, MenuFilter) ([]Dish, error)
	Dish(context.Context, int64, []byte, bool) (Dish, error)
}

type ManagementReader interface {
	List(context.Context, string, Query) (json.RawMessage, error)
}
