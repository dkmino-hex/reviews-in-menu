import { useEffect, useState } from "react";
import type { Category, ManagedReview } from "../api/client";
import { DatePicker } from "../components/DatePicker";
import {
  Choice,
  choices,
  Controls,
  Directory,
  Index,
  labels,
  useDetail,
  useLeaveWarning,
  useManagement,
  type Entry,
  type Save,
} from "./Management";
import { Pagination, usePagedList } from "./Pagination";

const priorities = { high: "Высокий", medium: "Средний", low: "Низкий" };
const statuses = { new: "Новая", in_progress: "В работе", resolved: "Решена" };
const stages = { planned: "Запланировано", in_progress: "В работе", done: "Выполнено" };
type LinkedReview = Pick<ManagedReview, "id" | "rating" | "body" | "created_at" | "content_version"> & {
  changed?: boolean;
  confirm?: boolean;
};
type Action = Category & {
  deadline: string;
  status: keyof typeof stages;
  result: string;
  completed_name: string | null;
  completed_at: string | null;
  overdue: boolean;
  issue_name: string;
  dish_name: string;
  issue_id: number;
};
type Issue = Entry & {
  locked: boolean;
  category_id: number;
  dish_id: number;
  priority: keyof typeof priorities;
  status: keyof typeof statuses;
  ratings: { before_average: number | null; after_average: number | null; before_count: number; after_count: number } | null;
  created_at: string;
  resolved_at: string | null;
  reviews: LinkedReview[];
  actions: Action[];
};
type Data = { dishes: { id: number; name: string }[]; categories: Entry[] };
const date = (value: string) => new Date(value).toLocaleDateString("ru-RU", { timeZone: "Europe/Moscow" });

const views = {
  issues: "Проблемы",
  active: "Активные мероприятия",
  overdue: "Просроченные",
  archive: "Архив",
  categories: "Категории проблем",
};
type Summary = Pick<Issue, "id" | "name" | "priority" | "dish_id" | "status"> & { review_count: number };

export function Quality({ active }: { active: boolean }) {
  const { data, busy, save, feedback, clear, revision } = useManagement<Data>("/admin/quality", active);
  const [view, setView] = useState("issues");
  const [filter, setFilter] = useState("");
  const [q, setQ] = useState("");
  const [opened, refresh] = useState(0);
  const [selected, setID] = useState<number>();
  const [dirty, setDirty] = useState(false);
  const [actionDirty, setActionDirty] = useState(false);
  useLeaveWarning(dirty || actionDirty);
  const list = usePagedList<Summary>("/admin/quality-issues", { status: filter, q }, revision + Number(active));
  const counts = (list.result as { counts?: Record<string, number> })?.counts;
  useEffect(() => {
    if (selected === undefined && list.result) setID(list.result.items[0]?.id ?? 0);
  }, [selected, list.result]);
  const id = selected ?? 0;
  const { record: issue, error } = useDetail<Issue>("/admin/quality-issues/" + id, id, revision + opened);
  function leave() {
    if ((dirty || actionDirty) && !window.confirm("В форме есть изменения. Сбросить их?")) return false;
    setDirty(false);
    setActionDirty(false);
    clear();
    return true;
  }
  function select(next: number) {
    if (next !== id && leave()) setID(next);
  }
  function saved(next: number) {
    setDirty(false);
    setID(next);
    setFilter("");
    list.setPage(1);
  }
  return (
    <fieldset className="management" disabled={busy} aria-label="Контроль качества">
      <div className="actions admin-menu-tabs" role="group" aria-label="Разделы контроля качества">
        {Object.entries(views).map(([key, title]) => (
          <button
            type="button"
            key={key}
            aria-pressed={view === key}
            onClick={() => {
              if (key !== view && leave()) {
                setView(key);
                setQ("");
                if (key === "issues") {
                  refresh((n) => n + 1);
                  list.reload();
                }
              }
            }}
          >
            {title}
          </button>
        ))}
      </div>
      {feedback}
      {data && view === "categories" && (
        <Directory
          dirty={dirty}
          setDirty={setDirty}
          items={data.categories}
          title="Категории проблем"
          resource="quality-categories"
          save={save}
        />
      )}
      {view !== "issues" && view !== "categories" && (
        <ActionList
          key={view + String(active)}
          view={view}
          open={(next) => {
            setView("issues");
            setID(next);
            refresh((n) => n + 1);
            list.reload();
            clear();
          }}
        />
      )}
      {data && view === "issues" && (
        <>
          <div className="actions quality-filters">
            <Choice
              label="Статус проблемы"
              value={filter}
              change={(v) => {
                if (leave()) {
                  setFilter(v);
                  list.setPage(1);
                  setID(undefined);
                }
              }}
              placeholder="Все статусы"
              options={labels(statuses)}
            />
            {Object.entries(statuses).map(([k, title]) => (
              <span key={k}>
                {title} <b>{counts?.[k] ?? 0}</b>
              </span>
            ))}
          </div>
          {(list.error || error) && <p role="alert">{list.error || error}</p>}
          <Index
            title="Контроль качества"
            items={list.result?.items ?? []}
            selected={id}
            select={select}
            add="Новая проблема"
            search={(v) => {
              setQ(v);
              list.setPage(1);
            }}
            paging={<Pagination page={list.page} more={!!list.result?.has_more} change={list.setPage} />}
            detail={(i) => (
              <>
                {data.dishes.find((d) => d.id === i.dish_id)?.name} · отзывов {i.review_count}
                <span className="quality-badges">
                  <span data-state={i.status}>{statuses[i.status]}</span>
                  <span data-state={i.priority}>{priorities[i.priority]} приоритет</span>
                </span>
              </>
            )}
          >
            {!data.dishes.length ? (
              <p>Сначала добавьте блюдо в разделе «Меню».</p>
            ) : !data.categories.length ? (
              <button type="button" onClick={() => setView("categories")}>
                Добавить категорию проблемы
              </button>
            ) : (id && !issue) || selected === undefined ? (
              <p>Загружаем…</p>
            ) : (
              <div className="stack">
                <IssueForm
                  key={id + "-" + issue?.version}
                  current={issue}
                  data={data}
                  save={save}
                  saved={saved}
                  edit={() => setDirty(true)}
                />
                {issue && <Actions key={issue.id} issue={issue} save={save} dirty={actionDirty} setDirty={setActionDirty} />}
              </div>
            )}
          </Index>
        </>
      )}
    </fieldset>
  );
}

function ActionList({ view, open }: { view: string; open: (id: number) => void }) {
  const list = usePagedList<Action>("/admin/quality-actions", { view });
  return (
    <section className="stack">
      {list.error && <p role="alert">{list.error}</p>}
      {list.result?.items.length === 0 && <p>Мероприятий пока нет.</p>}
      <ul className="admin-records stack">
        {list.result?.items.map((a) => (
          <li key={a.id}>
            <strong>{a.name}</strong>
            <p>
              {a.dish_name} · {a.issue_name}
            </p>
            <ActionSummary action={a} />
            <button type="button" onClick={() => open(a.issue_id)}>
              Открыть проблему
            </button>
          </li>
        ))}
      </ul>
      <Pagination page={list.page} more={!!list.result?.has_more} change={list.setPage} />
    </section>
  );
}
function ActionSummary({ action: a }: { action: Action }) {
  return (
    <>
      <small>
        {stages[a.status]} · срок {date(a.deadline)}
        {a.overdue && " · просрочено"}
      </small>
      {a.result && <p>{a.result}</p>}
      {a.status === "done" && (
        <small>
          Дата выполнения — {a.completed_at ? date(a.completed_at) : "неизвестно"} · Администратор —{" "}
          {a.completed_name ?? "неизвестно"}
        </small>
      )}
    </>
  );
}

function average(value: number | null, count: number) {
  return value == null ? "Нет оценок" : value.toLocaleString("ru-RU") + " ★ · оценок " + count;
}

function IssueForm({
  current,
  data,
  save,
  saved,
  edit,
}: {
  edit: () => void;
  current?: Issue;
  data: Data;
  save: Save;
  saved: (id: number) => void;
}) {
  const [dish, setDish] = useState(String(current?.dish_id ?? ""));
  const [category, setCategory] = useState(String(current?.category_id ?? ""));
  const [priority, setPriority] = useState<string>(current?.priority ?? "medium");
  const [status, setStatus] = useState<string>(current?.status ?? "new");
  const [links, setLinks] = useState(current?.reviews ?? []);
  async function submit(values?: object) {
    const id = await save("quality-issues", current, values);
    if (id !== undefined) saved(id);
  }
  return (
    <form
      className="stack"
      onChange={edit}
      onSubmit={(e) => {
        e.preventDefault();
        const fields = new FormData(e.currentTarget);
        void submit({
          name: fields.get("name"),
          description: fields.get("description"),
          dish_id: Number(dish),
          category_id: Number(category),
          priority,
          status,
          attach: links
            .filter((r) => r.confirm || !current?.reviews.some((v) => v.id === r.id))
            .map(({ id, content_version }) => ({ id, content_version })),
          detach: current?.reviews.filter((v) => !links.some((r) => r.id === v.id)).map((v) => v.id) ?? [],
        });
      }}
    >
      <h2>{current?.name ?? "Новая проблема"}</h2>
      {current && (
        <small>
          Создана {date(current.created_at)}
          {current.resolved_at && " · Решена " + date(current.resolved_at)}
        </small>
      )}
      {current?.ratings && (
        <div className="quality-links">
          <strong>Оценки блюда до и после решения</strong>
          <p>За 30 дней до решения — {average(current.ratings.before_average, current.ratings.before_count)}</p>
          <p>За первые 30 дней после — {average(current.ratings.after_average, current.ratings.after_count)}</p>
          <small>
            Учитываются опубликованные сейчас оценки по дате создания отзыва. После редактирования среднее может измениться.
            {current.resolved_at &&
              Date.now() - Date.parse(current.resolved_at) < 30 * 86400000 &&
              " Период после решения ещё не завершён."}
          </small>
        </div>
      )}
      <label>
        Название проблемы
        <input required name="name" maxLength={120} defaultValue={current?.name} />
      </label>
      <div className="admin-field-row">
        <Choice
          label="Блюдо"
          disabled={current?.locked || !!links.length}
          value={dish}
          change={(v) => {
            setDish(v);
            edit();
          }}
          placeholder="Выберите блюдо"
          options={choices(data.dishes)}
        />
        <Choice
          label="Категория проблемы"
          value={category}
          change={(v) => {
            setCategory(v);
            edit();
          }}
          placeholder="Выберите категорию"
          options={choices(data.categories)}
        />
      </div>
      {current?.locked && <small>Блюдо закреплено за историей проблемы.</small>}
      <label>
        Описание
        <textarea name="description" rows={3} maxLength={1500} defaultValue={current?.description} />
      </label>
      <div className="admin-field-row">
        <Choice
          label="Приоритет"
          value={priority}
          change={(v) => {
            setPriority(v);
            edit();
          }}
          options={labels(priorities)}
        />
        <Choice
          label="Состояние проблемы"
          value={status}
          change={(v) => {
            setStatus(v);
            edit();
          }}
          options={labels(statuses)}
        />
      </div>
      {dish && (
        <ReviewLinks
          key={dish}
          dish={dish}
          selected={links}
          change={(v) => {
            setLinks(v);
            edit();
          }}
        />
      )}
      <Controls current={current} saveLabel="Сохранить проблему" remove={() => void submit()} />
      {!current && <small>После сохранения можно добавить мероприятия и указать сроки.</small>}
    </form>
  );
}

function ReviewLinks({
  dish,
  selected,
  change,
}: {
  dish: string;
  selected: LinkedReview[];
  change: (rows: LinkedReview[]) => void;
}) {
  const { result, page, setPage, error } = usePagedList<ManagedReview>("/admin/reviews", { dish, status: "published" });
  function remove(id: number) {
    change(selected.filter((r) => r.id !== id));
  }
  return (
    <div className="stack quality-links">
      <strong>Связанные отзывы · {selected.length}</strong>
      {selected.length > 0 && (
        <div className="linked-reviews">
          {selected.map((r) => (
            <div key={r.id} className="admin-record-heading">
              <span>
                <small>
                  №{r.id} · {date(r.created_at)}
                </small>
                <br />
                {r.rating} ★ · {r.body || "Без комментария"}
              </span>
              {r.changed && (
                <span>
                  {r.confirm ? "Подтверждение при сохранении" : "Отзыв изменён или версия не проверена"}
                  {!r.confirm && (
                    <button
                      type="button"
                      onClick={() => change(selected.map((item) => (item === r ? { ...item, confirm: true } : item)))}
                    >
                      Подтвердить текст
                    </button>
                  )}
                </span>
              )}
              <button type="button" aria-label={"Отвязать отзыв №" + r.id} onClick={() => remove(r.id)}>
                Отвязать
              </button>
            </div>
          ))}
        </div>
      )}
      <details>
        <summary>Выбрать отзывы о блюде</summary>
        {error && <p role="alert">{error}</p>}
        {result?.items.length === 0 && <p>У блюда нет опубликованных отзывов.</p>}
        <div className="manage-checks">
          {result?.items.map((r) => (
            <label key={r.id}>
              <input
                type="checkbox"
                checked={selected.some((s) => s.id === r.id)}
                onChange={(e) => (e.target.checked ? change([...selected, r]) : remove(r.id))}
              />
              №{r.id} · {r.rating} ★ · {date(r.created_at)} · {r.body || "Без комментария"}
            </label>
          ))}
        </div>
        <div className="actions">
          {page > 1 && (
            <button type="button" onClick={() => setPage(page - 1)}>
              Назад
            </button>
          )}
          {result?.has_more && (
            <button type="button" onClick={() => setPage(page + 1)}>
              Дальше
            </button>
          )}
        </div>
      </details>
    </div>
  );
}

function Actions({
  issue,
  save,
  dirty,
  setDirty,
}: {
  issue: Issue;
  save: Save;
  dirty: boolean;
  setDirty: (v: boolean) => void;
}) {
  const [id, setID] = useState<number>();
  function select(next?: number) {
    if (id === next || (dirty && !window.confirm("Сбросить изменения мероприятия?"))) return;
    setDirty(false);
    setID(next);
  }
  const current = issue.actions.find((a) => a.id === id);
  return (
    <section className="quality-actions">
      <div className="admin-section-heading">
        <h2>Мероприятия</h2>
        {issue.status !== "resolved" && (
          <button type="button" onClick={() => select(0)}>
            + Добавить мероприятие
          </button>
        )}
      </div>
      {id !== undefined && (
        <ActionForm
          key={id + "-" + current?.version}
          issue={issue}
          current={current}
          save={save}
          cancel={() => select()}
          edit={() => setDirty(true)}
          close={() => {
            setDirty(false);
            setID(undefined);
          }}
        />
      )}
      {!issue.actions.length && id === undefined && <p>Мероприятий пока нет.</p>}
      <ul className="admin-records stack">
        {issue.actions.map((a) => (
          <li key={a.id}>
            <div className="admin-record-heading">
              <strong>{a.name}</strong>
              {a.status !== "done" && (
                <button type="button" onClick={() => select(a.id)}>
                  Изменить
                </button>
              )}
            </div>
            <ActionSummary action={a} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function ActionForm({
  issue,
  current,
  save,
  close,
  cancel,
  edit,
}: {
  issue: Issue;
  current?: Action;
  save: Save;
  close: () => void;
  cancel: () => void;
  edit: () => void;
}) {
  const [deadline, setDeadline] = useState(current?.deadline ?? "");
  const [status, setStatus] = useState<string>(current?.status ?? (issue.status === "resolved" ? "done" : "planned"));
  async function submit(values?: object) {
    if ((await save("quality-actions", current, values)) !== undefined) close();
  }
  return (
    <form
      className="stack"
      onChange={edit}
      onSubmit={(e) => {
        e.preventDefault();
        const fields = new FormData(e.currentTarget);
        void submit({ issue_id: issue.id, name: fields.get("name"), deadline, status, result: fields.get("result") });
      }}
    >
      <label>
        Мероприятие
        <input required name="name" maxLength={120} defaultValue={current?.name} />
      </label>
      <div className="admin-field-row">
        <div className="field-label">
          Срок
          <DatePicker
            label="Срок мероприятия"
            value={deadline}
            onChange={(v) => {
              setDeadline(v);
              edit();
            }}
            required
          />
        </div>
        <Choice
          label="Статус мероприятия"
          value={status}
          change={(v) => {
            setStatus(v);
            edit();
          }}
          options={labels(stages)}
        />
      </div>
      <label>
        Результат
        <textarea name="result" rows={2} maxLength={1500} required={status === "done"} defaultValue={current?.result} />
      </label>
      <Controls current={current} saveLabel="Сохранить мероприятие" cancel={cancel} remove={() => void submit()} />
    </form>
  );
}
