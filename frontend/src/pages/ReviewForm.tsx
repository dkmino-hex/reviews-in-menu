import { useState, type FormEvent } from "react";
import { APIError, message, type ManagedReview } from "../api/client";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { readReviewDraft, writeReviewDraft, type ReviewConflict, type ReviewInput } from "./reviewDrafts";

export function ReviewForm({ review, draftKey, submit, saved, loadLatest, outsidePage = false }: {
  draftKey: string;
  review?: ManagedReview;
  submit: (input: ReviewInput, replace: boolean, version?: number) => Promise<void>;
  saved: (replace: boolean, unchanged: boolean) => void;
  loadLatest?: () => Promise<ManagedReview>;
  outsidePage?: boolean;
}) {
  const [restored] = useState(() => {
    const draft = readReviewDraft(draftKey);
    return draft?.base?.id === review?.id ? draft : undefined;
  });
  const [base, setBase] = useState(restored?.base ?? review);
  const [input, setInput] = useState<ReviewInput>(restored?.input ?? { rating: review?.rating ?? 0, body: review?.body ?? "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState(restored ? "Черновик восстановлен" : "");
  const [stale, setStale] = useState(false);
  const [missing, setMissing] = useState(false);
  const [checkedOutsidePage, setCheckedOutsidePage] = useState(false);
  const [conflicts, setConflicts] = useState<ReviewConflict[]>(restored?.conflicts ?? []);
  const [replacement, setReplacement] = useState(false);
  const newer = !!(base && review && review.version > base.version);
  const unavailable = missing || base?.publication_state === "archived" || base?.publication_state === "removed";
  const needsRefresh = stale || newer || (outsidePage && !checkedOutsidePage);

  function keepDraft(next: ReviewInput, original: ManagedReview | undefined, overlaps: ReviewConflict[]) {
    const changed = next.rating !== (original?.rating ?? 0) || next.body !== (original?.body ?? "") || overlaps.length > 0;
    writeReviewDraft(draftKey, changed ? { input: next, base: original, conflicts: overlaps } : undefined);
  }

  function choose(field: keyof ReviewInput, value: string | number) {
    const next = field === "rating" ? { ...input, rating: Number(value) } : { ...input, body: String(value) };
    const overlaps = conflicts.filter(conflict => conflict.field !== field);
    setInput(next);
    setConflicts(overlaps);
    setNotice("");
    keepDraft(next, base, overlaps);
  }

  async function refreshVersion() {
    if (!loadLatest || !base || busy) return;
    setBusy(true);
    setError("");
    try {
      const current = await loadLatest();
      const next = { rating: current.rating, body: current.body };
      const overlaps: ReviewConflict[] = [];
      for (const field of ["rating", "body"] as const) {
        if (input[field] === base[field]) continue;
        if (current[field] !== base[field] && current[field] !== input[field]) {
          overlaps.push({ field, latest: current[field], draft: input[field] });
        }
        if (field === "rating") next.rating = input.rating;
        else next.body = input.body;
      }
      setInput(next);
      setBase(current);
      setCheckedOutsidePage(outsidePage);
      setConflicts(overlaps);
      keepDraft(next, current, overlaps);
      setStale(false);
      setNotice("");
    } catch (e) {
      if (e instanceof APIError && e.status === 404) setMissing(true);
      else setError(message(e));
    } finally { setBusy(false); }
  }

  function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || needsRefresh || unavailable || conflicts.length || !input.rating) return;
    const replace = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value") === "replace";
    if (replace) setReplacement(true);
    else void save(false);
  }

  async function save(replace: boolean) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await submit(input, replace, base?.version);
      writeReviewDraft(draftKey);
      if (!base) setInput({ rating: 0, body: "" });
      const unchanged = !!base && !replace && base.publication_state !== "hidden"
        && input.rating === base.rating && input.body.trim() === base.body;
      setNotice(unchanged ? "Изменений нет" : "Отзыв сохранён");
      saved(replace, unchanged);
    } catch (e) {
      if (base && loadLatest && e instanceof APIError && (e.status === 409 || e.status === 404)) setStale(true);
      setError(message(e));
    } finally { setBusy(false); }
  }

  return <><form className="review-sheet" onSubmit={send}>
    <fieldset className="stack review-fields" disabled={busy}>
      <legend>{base ? "Правка отзыва" : "Оставить отзыв"}</legend>
      {unavailable && <p role="status">Этот отзыв больше нельзя изменить. Черновик можно скопировать из поля комментария.</p>}
      {!unavailable && needsRefresh && <div className="stack">
        <p role="status">Загрузите текущее состояние отзыва. Черновик сохранён.</p>
        <div className="actions"><button type="button" onClick={() => void refreshVersion()}>Загрузить актуальный отзыв</button></div>
      </div>}
      {!unavailable && !needsRefresh && conflicts.map(({ field, latest, draft }) => <fieldset key={field} className="stack review-conflict">
        <legend>{field === "rating" ? "Изменилась оценка" : "Изменился комментарий"}</legend>
        <button type="button" onClick={() => choose(field, latest)}>Текущее: {latest === "" ? "пусто" : latest}</button>
        <button type="button" onClick={() => choose(field, draft)}>Моё: {draft === "" ? "пусто" : draft}</button>
      </fieldset>)}
      <fieldset className="rating-choice" disabled={unavailable}>
        <legend>Оценка</legend>
        {[1, 2, 3, 4, 5].map(rating => <label key={rating}>
          <input type="radio" name="rating" value={rating} required checked={input.rating === rating} onChange={() => choose("rating", rating)} />
          <span>{rating}<span aria-hidden="true">★</span></span>
        </label>)}
      </fieldset>
      <label>Комментарий (необязательно)<textarea name="body" rows={4} maxLength={3000} value={input.body}
        readOnly={unavailable} onChange={event => choose("body", event.target.value)} /></label>
      {!unavailable && <div className="actions">
        {!base && (input.rating > 0 || input.body) && <button type="button" onClick={() => {
          setInput({ rating: 0, body: "" });
          setNotice("");
          setError("");
          writeReviewDraft(draftKey);
        }}>Очистить черновик</button>}
        <button className="paper-button" disabled={needsRefresh || conflicts.length > 0}>{base?.publication_state === "hidden" ? "Исправить и отправить на повторную проверку" : "Отправить на проверку"}</button>
        {base?.publication_state === "published" && base.dish_visible !== false &&
          <button className="paper-button" value="replace" disabled={needsRefresh || conflicts.length > 0}>Заменить отзыв</button>}
      </div>}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
    </fieldset>
  </form>
    {replacement && <ConfirmDialog title="Заменить отзыв?" text="Новый отзыв отправится на проверку, а предыдущий перейдёт в архив."
      cancel={() => setReplacement(false)} confirm={() => { setReplacement(false); if (!needsRefresh && !unavailable) void save(true); }} />}
  </>;
}
