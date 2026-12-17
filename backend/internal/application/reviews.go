package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"review-breaker/backend/internal/domain"
)

type ReviewInput struct {
	Rating int    `json:"rating"`
	Body   string `json:"body"`
}

type PublicReview struct {
	ID        int64     `json:"id"`
	Rating    int       `json:"rating"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	Tone      *string   `json:"tone"`
	Helpful   int64     `json:"helpful"`
	Unhelpful int64     `json:"unhelpful"`
	MyVote    int       `json:"my_vote"`
	CanVote   bool      `json:"can_vote"`
}

type ManagedReview struct {
	ID               int64      `json:"id"`
	DishID           int64      `json:"dish_id"`
	DishName         string     `json:"dish_name"`
	DishVisible      bool       `json:"dish_visible"`
	Rating           int        `json:"rating"`
	Body             string     `json:"body"`
	PublicationState string     `json:"publication_state"`
	Version          int        `json:"version"`
	ModerationReason *string    `json:"moderation_reason"`
	CreatedAt        time.Time  `json:"created_at"`
	ArchivedAt       *time.Time `json:"archived_at"`
	Resubmitted      bool       `json:"resubmitted"`
	SubmittedAt      time.Time  `json:"submitted_at"`
	ContentVersion   int        `json:"content_version"`
}

type ReviewFeedback struct {
	Helpful   int64 `json:"helpful"`
	Unhelpful int64 `json:"unhelpful"`
	MyVote    int   `json:"my_vote"`
	CanVote   bool  `json:"can_vote"`
}

var ErrOwnReviewVote = errors.New("cannot vote for own review")
var ErrDishOffMenu = errors.New("dish off menu")

type ReviewReader interface {
	PublicReviews(context.Context, int64, int, []byte) ([]PublicReview, error)
	MyReview(context.Context, int64, int64) (ManagedReview, error)
	ReviewDishes(context.Context) (json.RawMessage, error)
	ManagedReviews(context.Context, int64, int, string, int64) ([]ManagedReview, int64, error)
}

type ReviewWriter interface {
	CreateReview(context.Context, int64, int64, ReviewInput) (int64, error)
	ChangeReview(context.Context, int64, int64, ReviewInput, int, bool) (int64, error)
	DeleteReview(context.Context, int64, int64, int64) (bool, error)
	Moderate(context.Context, int64, int64, string, string, int) error
	Vote(context.Context, int64, int64, int) (ReviewFeedback, error)
	CleanReviewArchive(context.Context) error
}

type Reviews struct {
	ReviewReader
	ReviewWriter
}

func (s Reviews) ModerateReview(ctx context.Context, actor, id int64, action, reason string, version int) error {
	needsReason := action == "hide" || action == "reject"
	if version < 1 || domain.ModerationTransitions[action] == nil || (needsReason && reason == "") || (reason != "" && !domain.ValidText(reason, 300)) {
		return domain.Invalid("Проверьте действие, версию и причину модерации (до 300 символов)")
	}
	return s.Moderate(ctx, actor, id, action, reason, version)
}
