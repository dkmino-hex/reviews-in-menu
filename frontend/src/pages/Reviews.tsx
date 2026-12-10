import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, APIError, json, message, type Dish, type ManagedReview, type PublicReview, type ReviewFeedback, type User } from "../api/client";
import { Pagination, usePagedList } from "./Pagination";
import { Stars } from "../components/Stars";
import { Icon } from "../components/Icon";
import { Select } from "../components/Select";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { ReviewForm } from "./ReviewForm";
import { restoredReviews, reviewDraftKey, writeReviewDraft } from "./reviewDrafts";

const dates = new Intl.DateTimeFormat("ru-RU", { dateStyle: "medium" });
const states = { pending: "На проверке", published: "Опубликован", hidden: "Отклонён", archived: "В архиве", removed: "Удалён" };
const moderationReasons = ["Оскорбления", "Спам или реклама", "Отзыв не о блюде", "Персональные данные"];
const moderationNotices: Record<string, string> = {
  approve: "Отзыв опубликован",
  reject: "Отзыв отклонён",
  hide: "Отзыв скрыт",
  restore: "Отзыв восстановлен",
};

export function DishReviews({ dishID, user }: { dishID: number; user: User | null | undefined }) {
  const { page, setPage, result, error } = usePagedList<PublicReview>(`/dishes/${dishID}/reviews`);
  return <section aria-labelledby="dish-reviews">
    <h2 id="dish-reviews">Комментарии гостей</h2>
    <p className="review-sort-note">Сначала полезные — по отметкам гостей</p>
    {error ? <p role="alert">{error}</p> : !result ? <p role="status">Загружаем отзывы…</p> : <>
      {result.items.length === 0 ? <p>Пока нет комментариев.</p> : <ul className="review-list">
        {result.items.map(review => <ReviewComment key={review.id} review={review} user={user} />)}
      </ul>}
      <Pagination page={page} more={result.has_more} change={setPage} />
    </>}
  </section>;
}

function ReviewComment({ review, user }: { review: PublicReview; user: User | null | undefined }) {
  const [feedback, setFeedback] = useState<ReviewFeedback>(review);
  useEffect(() => setFeedback(review), [review]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function vote(choice: -1 | 1) {
    setBusy(true); setError("");
    try {
      setFeedback(await json<ReviewFeedback>(`/reviews/${review.id}/helpfulness`, "PUT", { vote: feedback.my_vote === choice ? 0 : choice }));
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }
  return <li>
    <div className="review-meta"><Stars rating={review.rating} /><time dateTime={review.created_at}>{dates.format(new Date(review.created_at))}</time></div>
    <p className="review-body">{review.body}</p>
    {user?.role === "admin" ? <p>Полезно {feedback.helpful} · Не полезно {feedback.unhelpful}</p> : <div className="review-votes" role="group" aria-label="Полезность комментария">
      <span>Было полезно?</span>
      <button type="button" aria-pressed={feedback.my_vote === 1} disabled={busy || !feedback.can_vote} onClick={() => void vote(1)}><Icon name="up" />Полезно <b>{feedback.helpful}</b></button>
      <button type="button" aria-pressed={feedback.my_vote === -1} disabled={busy || !feedback.can_vote} onClick={() => void vote(-1)}><Icon name="down" />Не полезно <b>{feedback.unhelpful}</b></button>
    </div>}
    {!user && <p className="review-vote-note"><a href="#/login">Войдите</a>, чтобы отметить полезность</p>}
    {user?.role === "visitor" && !feedback.can_vote && <p className="review-vote-note">Это ваш комментарий</p>}
    {error && <p role="alert">{error}</p>}
  </li>;
}

export function ReviewManagement({ admin = false, userID }: { admin?: boolean; userID?: number }) {
  const path = admin ? "/admin/reviews" : "/me/reviews";
  const [queue, setQueue] = useState(admin);
  const [status, setStatus] = useState("");
  const [dish, setDish] = useState("");
  const [dishes, setDishes] = useState<Pick<Dish, "id" | "name">[]>([]);
  const [dishError, setDishError] = useState("");
  useEffect(() => {
    if (!admin) return;
    const c = new AbortController();
    api<Pick<Dish,"id"|"name">[]>("/admin/review-dishes", { signal: c.signal })
      .then(setDishes).catch(e => { if (!c.signal.aborted) setDishError(message(e)); });
    return () => c.abort();
  }, [admin]);
  const { page, setPage, result, error, reload } = usePagedList<ManagedReview>(path, { status: queue ? "pending" : status, dish: queue ? "" : dish });
  const [notice, setNotice] = useState("");
  const [openReviews, setOpenReviews] = useState(() => restoredReviews(admin ? undefined : userID));
  const pendingCount = useRef<number | undefined>(undefined);
  useEffect(() => { if (result?.pending_count !== undefined) pendingCount.current = result.pending_count; }, [result]);
  const queued = result?.pending_count ?? pendingCount.current;
  const items = result?.items ?? [];
  const retained = Object.values(openReviews).filter(review => !items.some(item => item.id === review.id));

  return <section className={admin ? "review-management" : undefined} aria-labelledby="review-management">
    <h2 id="review-management">{admin ? "Модерация отзывов" : "Мои отзывы"}</h2>
    <div className="actions review-toolbar" role="group" aria-label="Управление отзывами">
      {admin && <>
      <button type="button" aria-pressed={queue} onClick={() => {setQueue(true); setPage(1);}}>Ожидают проверки{queued !== undefined && (" (" + queued + ")")}</button>
      <button type="button" aria-pressed={!queue} onClick={() => {setQueue(false); setPage(1);}}>Все отзывы</button>
      </>}
      <button type="button" className="review-refresh" onClick={reload}>Обновить отзывы</button>
    </div>
    {admin && !queue && <div className="filters review-filters">
      <Select label="Статус отзыва" value={status} onChange={value => {setStatus(value); setPage(1);}} options={[{value:"",label:"Все статусы"},...Object.entries(states).map(([value,label])=>({value,label}))]} />
      <Select label="Блюдо" value={dish} onChange={value => {setDish(value); setPage(1);}} options={[{value:"",label:"Все блюда"},...dishes.map(d=>({value:String(d.id),label:d.name}))]} />
      {dishError && <p role="alert">{dishError}</p>}
    </div>}
    {notice && <p role="status">{notice}</p>}
    {error && <p role="alert">{error}</p>}
    {!result && !error && <p role="status">Загружаем отзывы…</p>}
    {result && !items.length && !retained.length && <p>Отзывов пока нет.</p>}
    {(result || retained.length > 0) && <ul className="review-list">
      {[...retained, ...items].map(review => <ReviewRow key={admin ? `${review.id}-${review.version}` : review.id}
        review={review} admin={admin} path={path + "/" + review.id} outsidePage={!!result && retained.includes(review)}
        initiallyEditing={!!openReviews[review.id]} draftKey={userID === undefined ? undefined : reviewDraftKey(userID, "edit", review.id)}
        onEditing={editing => setOpenReviews(current => {
          if (editing) return { ...current, [review.id]: review };
          const next = { ...current };
          delete next[review.id];
          return next;
        })}
        saved={text => { setNotice(text); reload(); }} />)}
    </ul>}
    {result && <Pagination page={page} more={result.has_more} change={setPage} />}
  </section>;
}

function ReviewRow({ review, admin, path, saved, onEditing, outsidePage, draftKey, initiallyEditing }: {
  review: ManagedReview; admin: boolean; path: string; saved: (text: string) => void; onEditing: (editing: boolean) => void; outsidePage: boolean; draftKey?: string; initiallyEditing: boolean;
}) {
  const [editing, setEditing] = useState(initiallyEditing);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const hidden = review.publication_state === "hidden";
  const pending = review.publication_state === "pending";
  const [reason, setReason] = useState("");
  const [confirmation, setConfirmation] = useState<"delete" | "remove">();
  const [removeReason, setRemoveReason] = useState("");

  async function moderate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const action = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value") ?? (pending ? "approve" : hidden ? "restore" : "hide");
    const data = new FormData(event.currentTarget);
    const explanation = reason === "other" ? String(data.get("reason") ?? "") : reason;
    if (action === "remove") { setRemoveReason(explanation); setConfirmation("remove"); return; }
    const needsReason = action === "reject" || action === "hide";
    await perform(
      () => json(path, "PATCH", { action, reason: needsReason ? explanation : "", version: review.version }),
      moderationNotices[action] ?? "Отзыв удалён",
    );
  }

  async function perform(call: () => Promise<void>, notice: string) {
    setBusy(true);
    setError("");
    try { await call(); saved(notice); }
    catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  function toggleEditing() {
    if (editing && draftKey) writeReviewDraft(draftKey);
    setEditing(!editing);
    onEditing(!editing);
  }

  function deleteReview() {
    setConfirmation(undefined);
    const remove = confirmation === "remove";
    void perform(
      () => remove
        ? json(path, "PATCH", { action: "remove", reason: removeReason, version: review.version })
        : api(path + "?version=" + review.version, { method: "DELETE" }),
      "Отзыв удалён",
    );
  }

  const inactive = review.publication_state === "archived" || review.publication_state === "removed";
  const offMenu = review.dish_visible === false;
  const dishLink = offMenu ? "#/admin?dish=" + review.dish_id : "#/dishes/" + review.dish_id;
  const date = pending && admin ? review.submitted_at : review.created_at;
  const reasonLabel = pending ? "Причина отклонения" : "Причина скрытия";

  return <li className={admin ? "moderation-card" : undefined}>
    <h3>{offMenu && !admin ? review.dish_name : <a href={dishLink}>{review.dish_name}</a>}</h3>
    {offMenu && <small>Блюдо снято с меню</small>}
    <div className="review-meta">
      <Stars rating={review.rating} />
      <span>{states[review.publication_state]}</span>
      {pending && admin && <span>{review.resubmitted ? "Повторная проверка" : "Новый"}</span>}
      <time dateTime={date}>{dates.format(new Date(date))}</time>
    </div>
    <p className="review-body">{review.body || "Без комментария"}</p>
    {review.moderation_reason && <p>Причина скрытия — {review.moderation_reason}</p>}
    {review.archived_at && <p>В архиве с {dates.format(new Date(review.archived_at))}</p>}
    {admin && !inactive && <form onSubmit={moderate} className="stack narrow">
      {!hidden && <div className="field-label">{reasonLabel}
        <Select label={reasonLabel} value={reason} onChange={setReason}
          options={[{value:"", label:"Выберите причину"}, ...moderationReasons.map(item => ({value:item,label:item})), {value:"other",label:"Другое"}]} />
      </div>}
      {!hidden && reason === "other" && <label>Пояснение<input name="reason" maxLength={300} required /></label>}
      <div className="actions">
        {pending ? <><button disabled={busy} value="approve" formNoValidate>Одобрить</button>
          <button disabled={busy || !reason} value="reject">Отклонить</button></> : <>
          <button disabled={busy || (!hidden && !reason)} value={hidden ? "restore" : "hide"}>{hidden ? "Восстановить" : "Скрыть"}</button>
          <button disabled={busy} value="remove" formNoValidate>Удалить</button></>}
      </div>
    </form>}
    {!admin && (editing || !inactive) && <>
      <div className="actions">
        <button disabled={busy} aria-expanded={editing} onClick={toggleEditing}>{editing ? "Отменить правку" : "Изменить"}</button>
        <button disabled={busy || editing} onClick={() => setConfirmation("delete")}>Удалить</button>
      </div>
      {editing && draftKey && <ReviewForm review={review} draftKey={draftKey} outsidePage={outsidePage}
        loadLatest={() => api<ManagedReview>(path)}
        submit={(input, replace, version) => json(replace ? path + "/replace" : path, replace ? "POST" : "PATCH", { ...input, version })}
        saved={(replace, unchanged) => {
          if (unchanged) return;
          setEditing(false);
          onEditing(false);
          saved(replace ? "Новый отзыв на проверке, прежний в архиве" : "Отзыв отправлен на проверку");
        }} />}
    </>}
    {error && <p role="alert">{error}</p>}
    {confirmation && <ConfirmDialog title="Удалить отзыв?" text={confirmation === "remove" || hidden || !!review.moderation_reason ? "Отзыв будет удалён. Повторная публикация для этого блюда станет недоступна автору." : "Отзыв будет удалён из вашего профиля и карточки блюда."}
      cancel={() => setConfirmation(undefined)} confirm={deleteReview} />}
  </li>;
}
