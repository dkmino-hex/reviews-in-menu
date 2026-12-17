package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

func (s server) reviewRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/dishes/{id}/reviews", s.createReview)
	m.HandleFunc("GET /api/v1/dishes/{id}/reviews", s.publicReviews)
	m.HandleFunc("GET /api/v1/me/reviews", s.myReviews)
	m.HandleFunc("GET /api/v1/me/reviews/{id}", s.myReview)
	m.HandleFunc("PATCH /api/v1/me/reviews/{id}", s.editReview)
	m.HandleFunc("POST /api/v1/me/reviews/{id}/replace", s.replaceReview)
	m.HandleFunc("DELETE /api/v1/me/reviews/{id}", s.deleteOwnReview)
	m.HandleFunc("GET /api/v1/admin/reviews", s.moderationReviews)
	m.HandleFunc("GET /api/v1/admin/review-dishes", s.reviewDishes)
	m.HandleFunc("PATCH /api/v1/admin/reviews/{id}", s.moderateReview)
	m.HandleFunc("PUT /api/v1/reviews/{id}/helpfulness", s.voteReview)
}

func (s server) reviewAuthor(w http.ResponseWriter, r *http.Request) (user, bool) {
	author, ok := s.require(w, r, false)
	if !ok {
		return author, false
	}
	if author.Role != "visitor" {
		fail(w, http.StatusForbidden, "Отзывы могут оставлять только посетители")
		return author, false
	}
	return author, true
}

type reviewInput = application.ReviewInput

func validateReview(w http.ResponseWriter, in *reviewInput) bool {
	in.Body = clean(in.Body)
	if in.Rating < 1 || in.Rating > 5 {
		fail(w, http.StatusBadRequest, "Укажите оценку от 1 до 5")
		return false
	}
	if in.Body != "" && !validText(in.Body, 3000) {
		fail(w, http.StatusBadRequest, "Комментарий должен содержать не более 3000 символов и не включать нулевой символ")
		return false
	}
	return true
}

func (s server) createReview(w http.ResponseWriter, r *http.Request) {
	author, ok := s.reviewAuthor(w, r)
	if !ok {
		return
	}

	dishID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in reviewInput
	if !decode(w, r, &in) || !validateReview(w, &in) {
		return
	}

	id, err := s.reviews.CreateReview(r.Context(), dishID, author.ID, in)
	switch {
	case errors.Is(err, application.ErrMissing):
		fail(w, http.StatusNotFound, "Блюдо не найдено")
	case errors.Is(err, application.ErrDuplicate):
		fail(w, http.StatusConflict, "Для этого блюда уже есть действующий отзыв или ограничение модерации")
	case err != nil:
		internal(w, err)
	default:
		reply(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func (s server) publicReviews(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	page, ok := pageNumber(w, r)
	if !ok {
		return
	}
	result, err := s.reviews.PublicReviews(r.Context(), id, page, sessionHash(r))
	if errors.Is(err, application.ErrMissing) {
		fail(w, 404, "Блюдо не найдено")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	pageReply(w, result)
}

func (s server) myReviews(w http.ResponseWriter, r *http.Request) {
	author, ok := s.reviewAuthor(w, r)
	if ok {
		s.managedReviews(w, r, author.ID)
	}
}

func (s server) myReview(w http.ResponseWriter, r *http.Request) {
	author, ok := s.reviewAuthor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	review, err := s.reviews.MyReview(r.Context(), id, author.ID)
	if err != nil {
		reviewChangeError(w, err)
		return
	}
	reply(w, 200, review)
}

func (s server) reviewDishes(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); !ok {
		return
	}
	raw, err := s.reviews.ReviewDishes(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, 200, raw)
}

func (s server) moderationReviews(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, true); ok {
		s.managedReviews(w, r, 0)
	}
}

func (s server) managedReviews(w http.ResponseWriter, r *http.Request, author int64) {
	page, ok := pageNumber(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	status := r.URL.Query().Get("status")
	dish, valid := optionalID(r.URL.Query().Get("dish"))
	if !valid || (status != "" && status != "pending" && status != "published" && status != "hidden" && status != "removed" && status != "archived") {
		fail(w, 400, "Неверный фильтр отзывов")
		return
	}
	result, pending, err := s.reviews.ManagedReviews(ctx, author, page, status, dish)
	if err != nil {
		internal(w, err)
		return
	}
	if author == 0 {
		more := len(result) > 20
		if more {
			result = result[:20]
		}
		reply(w, 200, map[string]any{"items": result, "has_more": more, "pending_count": pending})
		return
	}
	pageReply(w, result)
}

func (s server) editReview(w http.ResponseWriter, r *http.Request) {
	s.changeOwnReview(w, r, false)
}

func (s server) replaceReview(w http.ResponseWriter, r *http.Request) {
	s.changeOwnReview(w, r, true)
}

func reviewChangeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, application.ErrMissing):
		fail(w, 404, "Отзыв не найден")
	case errors.Is(err, application.ErrDishOffMenu):
		fail(w, 409, "Блюдо снято с меню. Создать новый отзыв пока нельзя.")
	case errors.Is(err, domain.ErrReviewConflict):
		fail(w, 409, "Отзыв изменился или действие недоступно для его состояния. Обновите список.")
	default:
		internal(w, err)
	}
}

func (s server) changeOwnReview(w http.ResponseWriter, r *http.Request, replace bool) {
	author, ok := s.reviewAuthor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		reviewInput
		Version int `json:"version"`
	}
	if !decode(w, r, &in) || !validateReview(w, &in.reviewInput) {
		return
	}
	if in.Version < 1 {
		fail(w, 400, "Укажите версию отзыва")
		return
	}
	newID, err := s.reviews.ChangeReview(r.Context(), id, author.ID, in.reviewInput, in.Version, replace)
	if err != nil {
		reviewChangeError(w, err)
		return
	}
	if replace {
		reply(w, 201, map[string]int64{"id": newID})
		return
	}
	w.WriteHeader(204)
}

func (s server) deleteOwnReview(w http.ResponseWriter, r *http.Request) {
	author, ok := s.reviewAuthor(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var version int64
	if r.URL.Query().Has("version") {
		var err error
		version, err = strconv.ParseInt(r.URL.Query().Get("version"), 10, 32)
		if err != nil || version < 1 {
			fail(w, 400, "Укажите версию отзыва")
			return
		}
	}
	deleted, err := s.reviews.DeleteReview(r.Context(), id, author.ID, version)
	if err != nil {
		reviewChangeError(w, err)
		return
	}
	if !deleted {
		reviewChangeError(w, domain.ErrReviewConflict)
		return
	}
	w.WriteHeader(204)
}

func (s server) moderateReview(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.require(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Action  string `json:"action"`
		Reason  string `json:"reason"`
		Version int    `json:"version"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Reason = clean(in.Reason)
	err := s.reviews.ModerateReview(r.Context(), admin.ID, id, in.Action, in.Reason, in.Version)
	var invalid domain.Invalid
	if errors.As(err, &invalid) {
		fail(w, 400, string(invalid))
		return
	}
	if err != nil {
		reviewChangeError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s server) voteReview(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, false)
	if !ok {
		return
	}
	if u.Role != "visitor" {
		fail(w, 403, "Голосовать могут только посетители")
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Vote *int `json:"vote"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Vote == nil || *in.Vote < -1 || *in.Vote > 1 {
		fail(w, 400, "Укажите vote: 1 — полезно, -1 — не полезно, 0 — снять отметку")
		return
	}
	result, err := s.reviews.Vote(r.Context(), id, u.ID, *in.Vote)
	switch {
	case errors.Is(err, application.ErrOwnReviewVote):
		fail(w, 403, "Нельзя оценивать полезность своего комментария")
	case errors.Is(err, application.ErrMissing), errors.Is(err, application.ErrDishOffMenu):
		fail(w, 404, "Опубликованный комментарий не найден")
	case err != nil:
		internal(w, err)
	default:
		reply(w, 200, result)
	}
}
