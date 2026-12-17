package postgres

import (
	"review-breaker/backend/internal/application"
	"review-breaker/backend/internal/domain"
)

func (t transaction) LockParent(id, issue int64) (string, error) {
	var status string
	err := t.tx.QueryRow(t.ctx, `SELECT status FROM quality_issue WHERE id=CASE WHEN $1::bigint=0 THEN $2::bigint ELSE (SELECT issue_id FROM quality_action WHERE id=$1) END FOR UPDATE`, id, issue).Scan(&status)
	return status, err
}

const frozen = `(q.ever_resolved OR EXISTS (SELECT FROM quality_issue_review WHERE issue_id=q.id) OR EXISTS(SELECT FROM quality_action WHERE issue_id=q.id))`

func (t transaction) IssueState(id int64) (domain.IssueState, error) {
	var state domain.IssueState
	err := t.tx.QueryRow(t.ctx, "SELECT dish_id,"+frozen+",EXISTS(SELECT FROM quality_action WHERE issue_id=q.id AND status<>'done') FROM quality_issue q WHERE id=$1", id).Scan(&state.DishID, &state.Frozen, &state.Pending)
	return state, err
}

func (t transaction) SaveAction(actor, id int64, in application.ActionInput) (int64, error) {
	var err error
	if id == 0 {
		err = t.tx.QueryRow(t.ctx, `INSERT INTO quality_action(issue_id,name,deadline,status,result,completed_at,completed_by)
 VALUES($1,$2,$3::text::date,$4,$5,CASE WHEN $4='done' THEN now() END,CASE WHEN $4='done' THEN $6::bigint END) RETURNING id`, in.IssueID, in.Name, in.Deadline, in.Status, in.Result, actor).Scan(&id)
	} else {
		_, err = t.tx.Exec(t.ctx, `UPDATE quality_action SET name=$2,deadline=$3::text::date,status=$4,result=$5,version=version+1,
 completed_at=CASE WHEN $4='done' THEN now() END,completed_by=CASE WHEN $4='done' THEN $6::bigint END WHERE id=$1`, id, in.Name, in.Deadline, in.Status, in.Result, actor)
	}
	return id, err
}

func (t transaction) SaveIssue(id int64, in application.IssueInput) (int64, error) {
	var err error
	if id == 0 {
		err = t.tx.QueryRow(t.ctx, `INSERT INTO quality_issue(dish_id,category_id,name,description,priority,status,resolved_at,ever_resolved)
 VALUES($1,$2,$3,$4,$5,$6,CASE WHEN $6='resolved' THEN now() END,$6='resolved') RETURNING id`, in.DishID, in.CategoryID, in.Name, in.Description, in.Priority, in.Status).Scan(&id)
	} else {
		_, err = t.tx.Exec(t.ctx, `UPDATE quality_issue SET dish_id=$2,category_id=$3,name=$4,description=$5,priority=$6,status=$7,
 resolved_at=CASE WHEN $7='resolved' THEN coalesce(resolved_at,now()) END,ever_resolved=ever_resolved OR $7='resolved',version=version+1 WHERE id=$1`, id, in.DishID, in.CategoryID, in.Name, in.Description, in.Priority, in.Status)
	}
	if err != nil {
		return 0, err
	}
	if len(in.Detach) > 0 {
		tag, err := t.tx.Exec(t.ctx, `DELETE FROM quality_issue_review l USING review r WHERE l.issue_id=$1 AND l.review_id=r.id AND r.id=ANY($2) AND r.publication_state='published'`, id, in.Detach)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() != int64(len(in.Detach)) {
			return 0, application.ErrStale
		}
	}
	if len(in.Attach) > 0 {
		ids := make([]int64, len(in.Attach))
		revisions := make([]int, len(ids))
		for i, r := range in.Attach {
			ids[i] = r.ID
			revisions[i] = r.ContentVersion
		}
		tag, err := t.tx.Exec(t.ctx, `INSERT INTO quality_issue_review(issue_id,review_id,dish_id,confirmed_version)
 SELECT $1,r.id,r.dish_id,r.content_version FROM review r JOIN unnest($2::bigint[],$3::integer[]) a(id,v) ON r.id=a.id AND r.content_version=a.v
 WHERE r.dish_id=$4 AND publication_state='published' ORDER BY r.id FOR SHARE OF r
 ON CONFLICT(issue_id,review_id) DO UPDATE SET confirmed_version=excluded.confirmed_version`, id, ids, revisions, in.DishID)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return 0, application.ErrStale
		}
	}
	return id, nil
}

const actionFields = `to_jsonb(a) || jsonb_build_object('completed_name',u.display_name,'overdue',a.status<>'done' AND a.deadline<(now() AT TIME ZONE 'Europe/Moscow')::date)`
const issueDetail = `SELECT to_jsonb(q) || jsonb_build_object('locked',` + frozen + `,
 'ratings',CASE WHEN q.resolved_at IS NOT NULL THEN (
    SELECT json_build_object(
      'before_average',round(avg(rating) FILTER (WHERE created_at<q.resolved_at),2),
      'before_count',count(*) FILTER (WHERE created_at<q.resolved_at),
      'after_average',round(avg(rating) FILTER (WHERE created_at>=q.resolved_at),2),
      'after_count',count(*) FILTER (WHERE created_at>=q.resolved_at))
    FROM review WHERE dish_id=q.dish_id AND publication_state='published'
      AND created_at>=q.resolved_at-interval '30 days'
      AND created_at<q.resolved_at+interval '30 days' AND created_at<=now()
  ) END,

 'reviews',ARRAY(SELECT json_build_object('id',r.id,'body',r.body,'rating',r.rating,'created_at',r.created_at,'content_version',r.content_version,
 'changed',l.confirmed_version IS DISTINCT FROM r.content_version)
 FROM quality_issue_review l JOIN review r ON r.id=l.review_id WHERE l.issue_id=q.id AND r.publication_state='published' ORDER BY r.created_at DESC,r.id DESC),
 'actions',ARRAY(SELECT ` + actionFields + ` FROM quality_action a LEFT JOIN app_user u ON u.id=a.completed_by WHERE a.issue_id=q.id ORDER BY a.deadline,a.id))
 FROM quality_issue q WHERE q.id=$1`
const issuesPage = `SELECT json_build_object(
 'counts',(SELECT coalesce(json_object_agg(status,n),'{}') FROM (SELECT status,count(*) n FROM quality_issue WHERE strpos(lower(name),lower($3))>0 GROUP BY status)c),
 'items',ARRAY(SELECT json_build_object('id',q.id,'name',q.name,'dish_id',q.dish_id,'priority',q.priority,'status',q.status,'review_count',
 (SELECT count(*) FROM quality_issue_review l JOIN review r ON r.id=l.review_id WHERE l.issue_id=q.id AND r.publication_state='published'))
 FROM quality_issue q WHERE ($1='' OR q.status=$1) AND strpos(lower(q.name),lower($3))>0 ORDER BY q.status='resolved',q.priority='high' DESC,q.priority='medium' DESC,q.id DESC LIMIT 20 OFFSET $2),
 'has_more',EXISTS(SELECT FROM quality_issue WHERE ($1='' OR status=$1) AND strpos(lower(name),lower($3))>0 OFFSET $2+20))`
const actionsPage = `WITH filtered AS (
 SELECT a.*,q.name issue_name,d.name dish_name FROM quality_action a JOIN quality_issue q ON q.id=a.issue_id JOIN dish d ON d.id=q.dish_id
 WHERE CASE $1::text WHEN 'archive' THEN a.status='done' WHEN 'overdue' THEN a.status<>'done' AND a.deadline<(now() AT TIME ZONE 'Europe/Moscow')::date ELSE a.status<>'done' END
 ORDER BY a.deadline,a.id LIMIT 21 OFFSET $2)
 SELECT json_build_object('items',ARRAY(SELECT ` + actionFields + ` FROM filtered a LEFT JOIN app_user u ON u.id=a.completed_by ORDER BY a.deadline,a.id LIMIT 20),'has_more',(SELECT count(*)>20 FROM filtered))`
