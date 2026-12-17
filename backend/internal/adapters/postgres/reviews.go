package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

const managedReviewSelect = `SELECT r.id,r.dish_id,d.name,d.visible,r.rating,r.body,r.publication_state,
		r.version,r.moderation_reason,r.created_at,r.archived_at,r.resubmitted,r.submitted_at,r.content_version
		FROM review r JOIN dish d ON d.id=r.dish_id`
const managedReviewListed = `(r.publication_state IN ('pending','published','hidden','removed')
		  OR (r.publication_state='archived' AND r.archived_at>now()-interval '30 days'))`

func (s *Store) CreateReview(ctx context.Context, dishID, authorID int64, in application.ReviewInput) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, `INSERT INTO review (dish_id, author_id, rating, body)
		SELECT id, $2, $3, $4 FROM dish WHERE id = $1 AND visible FOR SHARE
		RETURNING id`, dishID, authorID, in.Rating, in.Body).Scan(&id)

	return id, translate(err)
}

func (s *Store) PublicReviews(ctx context.Context, id int64, page int, hash []byte) ([]application.PublicReview, error) {
	var exists bool

	if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dish WHERE id=$1 AND visible)", id).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, application.ErrMissing
	}
	rows, err := s.db.Query(ctx, `SELECT r.id,r.rating,r.body,r.created_at,a.tone,
		coalesce(v.helpful,0),coalesce(v.unhelpful,0),coalesce(m.vote,0),
		coalesce(u.role='visitor' AND u.id<>r.author_id,false) FROM review r JOIN dish d ON d.id=r.dish_id AND d.visible
		LEFT JOIN published_review_sentiment a ON a.review_id=r.id
		LEFT JOIN review_vote_totals v ON v.review_id=r.id
		LEFT JOIN app_session s ON s.token_hash=$3 AND s.expires_at>now()
		LEFT JOIN app_user u ON u.id=s.user_id AND NOT u.blocked
		LEFT JOIN review_vote m ON m.review_id=r.id AND m.user_id=u.id
		WHERE r.dish_id=$1 AND r.publication_state='published' AND r.body<>''
		ORDER BY coalesce(v.helpful,0)-coalesce(v.unhelpful,0) DESC,
		coalesce(v.helpful,0) DESC,r.created_at DESC,r.id DESC LIMIT 21 OFFSET $2`, id, (page-1)*20, hash)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[application.PublicReview])
}

func (s *Store) MyReview(ctx context.Context, id, authorID int64) (application.ManagedReview, error) {
	rows, err := s.db.Query(ctx, managedReviewSelect+" WHERE r.id=$1 AND r.author_id=$2 AND "+managedReviewListed, id, authorID)

	if err != nil {
		return application.ManagedReview{}, err
	}
	v, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[application.ManagedReview])
	return v, translate(err)
}

func (s *Store) ReviewDishes(ctx context.Context) (json.RawMessage, error) {
	return s.raw(ctx, "SELECT coalesce(json_agg(d ORDER BY d.name,d.id),'[]') FROM (SELECT id,name FROM dish) d")
}

func (s *Store) ManagedReviews(ctx context.Context, author int64, page int, status string, dish int64) ([]application.ManagedReview, int64, error) {
	rows, err := s.db.Query(ctx, managedReviewSelect+`
		WHERE ($1::bigint=0 OR r.author_id=$1) AND `+managedReviewListed+`
          AND ($3='' OR r.publication_state=$3) AND ($4::bigint=0 OR r.dish_id=$4)
		ORDER BY CASE WHEN $3='pending' THEN r.submitted_at END ASC,
                 CASE WHEN $3<>'pending' THEN r.created_at END DESC,r.id DESC LIMIT 21 OFFSET $2`, author, (page-1)*20, status, dish)

	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[application.ManagedReview])
	var count int64
	if err == nil && author == 0 {
		err = s.db.QueryRow(ctx, "SELECT count(*) FROM review WHERE publication_state='pending'").Scan(&count)
	}
	return items, count, err
}

func lockReviewDish(ctx context.Context, tx pgx.Tx, reviewID, authorID int64) error {
	var visible bool
	err := tx.QueryRow(ctx, `SELECT d.visible FROM dish d JOIN review r ON r.dish_id=d.id
 WHERE r.id=$1 AND ($2::bigint=0 OR r.author_id=$2) FOR SHARE OF d`, reviewID, authorID).Scan(&visible)
	if err == nil && !visible {
		return application.ErrDishOffMenu
	}
	return err
}

func replacePublishedReview(ctx context.Context, tx pgx.Tx, id, dishID, authorID int64, in application.ReviewInput) (int64, error) {
	if _, err := tx.Exec(ctx, "UPDATE review SET publication_state='archived',archived_at=now(),version=version+1 WHERE id=$1", id); err != nil {
		return 0, err
	}
	var newID int64
	err := tx.QueryRow(ctx, `INSERT INTO review(dish_id,author_id,rating,body,resubmitted) VALUES ($1,$2,$3,$4,true)
		RETURNING id`, dishID, authorID, in.Rating, in.Body).Scan(&newID)
	return newID, err
}

func (s *Store) ChangeReview(ctx context.Context, id, authorID int64, in application.ReviewInput, expected int, replace bool) (int64, error) {
	var newID int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if replace {
			if err := lockReviewDish(ctx, tx, id, authorID); err != nil {
				return err
			}
		}
		var dishID int64
		var version int
		var state string
		var current application.ReviewInput
		err := tx.QueryRow(ctx, `SELECT dish_id,version,publication_state,rating,body FROM review
			WHERE id=$1 AND author_id=$2 FOR UPDATE`, id, authorID).Scan(&dishID, &version, &state, &current.Rating, &current.Body)
		if err != nil {
			return err
		}
		if version != expected {
			return domain.ErrReviewConflict
		}
		if !domain.CanEdit(state, replace) {
			return domain.ErrReviewConflict
		}
		if replace {
			newID, err = replacePublishedReview(ctx, tx, id, dishID, authorID, in)
			return err
		}

		if current == in && state != "hidden" {
			return nil
		}
		if _, err := tx.Exec(ctx, "DELETE FROM review_vote WHERE review_id=$1", id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE review
			SET content_version=content_version+CASE WHEN rating<>$2 OR body<>$3 THEN 1 ELSE 0 END,rating=$2,body=$3,version=version+1,publication_state='pending',
				resubmitted=(resubmitted OR publication_state<>'pending'),submitted_at=now()
			WHERE id=$1`, id, in.Rating, in.Body)
		return err
	})

	return newID, translate(err)
}

func (s *Store) DeleteReview(ctx context.Context, id, authorID, version int64) (bool, error) {
	var deleted bool
	err := s.db.QueryRow(ctx, `WITH current AS (
		SELECT id,version FROM review WHERE id=$1 AND author_id=$2
		  AND publication_state IN ('published','hidden','pending') FOR UPDATE
	), updated AS (UPDATE review SET
		publication_state=CASE WHEN publication_state='hidden' OR moderation_reason IS NOT NULL THEN 'removed' ELSE 'deleted' END,
		version=review.version+1 FROM current
		WHERE review.id=current.id AND ($3::integer=0 OR current.version=$3)
		RETURNING review.id)
		SELECT EXISTS(SELECT 1 FROM updated) FROM current`, id, authorID, version).Scan(&deleted)

	return deleted, translate(err)
}

func (s *Store) Moderate(ctx context.Context, actor, id int64, action, reason string, expected int) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var state string
		var version int
		if err := tx.QueryRow(ctx, "SELECT publication_state,version FROM review WHERE id=$1 FOR UPDATE", id).Scan(&state, &version); err != nil {
			return err
		}
		state, err := domain.Moderate(action, state, version, expected)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE review SET publication_state=$2,version=version+1,
			moderation_reason=CASE WHEN $2='published' THEN NULL
				WHEN $2='removed' AND $3='' THEN moderation_reason ELSE NULLIF($3,'') END
			WHERE id=$1`, id, state, reason)
		if err != nil {
			return err
		}
		return event(ctx, tx, actor, action, "review", id, map[string]string{"reason": reason, "status": state})
	})
	return translate(err)
}

func (s *Store) Vote(ctx context.Context, id, userID int64, vote int) (application.ReviewFeedback, error) {
	var result application.ReviewFeedback

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockReviewDish(ctx, tx, id, 0); err != nil {
			return err
		}
		var author int64
		if err := tx.QueryRow(ctx, `SELECT author_id FROM review
			WHERE id=$1 AND publication_state='published' AND body<>'' FOR UPDATE`, id).Scan(&author); err != nil {
			return err
		}
		if author == userID {
			return application.ErrOwnReviewVote
		}
		var err error
		if vote == 0 {
			_, err = tx.Exec(ctx, "DELETE FROM review_vote WHERE review_id=$1 AND user_id=$2", id, userID)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO review_vote(review_id,user_id,vote) VALUES ($1,$2,$3)
				ON CONFLICT (review_id,user_id) DO UPDATE SET vote=excluded.vote`, id, userID, vote)
		}
		if err != nil {
			return err
		}
		result.MyVote, result.CanVote = vote, true
		return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE vote=1),count(*) FILTER (WHERE vote=-1)
			FROM review_vote WHERE review_id=$1`, id).Scan(&result.Helpful, &result.Unhelpful)
	})

	return result, translate(err)
}

func (s *Store) CleanReviewArchive(ctx context.Context) error {
	_, err := s.db.Exec(ctx, "DELETE FROM review WHERE publication_state='archived' AND archived_at<=now()-interval '30 days'")
	return err
}
