import { useState, type FormEvent } from "react";
import { APIError, json, message, type AuditEvent, type Visitor } from "../api/client";
import { DatePicker } from "../components/DatePicker";
import { Select } from "../components/Select";
import { rubles } from "../currency";
import { Pagination, usePagedList } from "./Pagination";

const auditFields: Record<string,string> = {
  completed_at:"Дата выполнения", completed_by:"Администратор", ever_resolved:"Решалась ранее", recipe:"Рецептура", allergens:"Аллергены", unit:"Единица", dish_id:"Блюдо", issue_id:"Проблема",
  reviews:"Отзывы", deadline:"Срок", result:"Результат", priority:"Приоритет", resolved_at:"Дата решения", created_at:"Дата создания",
  name:"Название",price:"Цена",category_id:"Категория",description:"Описание",ingredients:"Состав",portion_value:"Порция",portion_unit:"Единица",visible:"В меню",image_key:"Фото",aliases:"Другие названия",blocked:"Доступ",reason:"Причина",status:"Статус"};
const auditActions: Record<string, string> = {
  "dish.recipe": "Изменена рецептура",
  approve: "Отзыв одобрен", reject: "Отзыв отклонён", "dish.delete": "Удалено блюдо", "category.delete": "Удалена категория", "dish.visibility": "Изменена видимость блюда",
  "category.create": "Создана категория", "category.update": "Изменена категория",
  "dish.create": "Добавлено блюдо", "dish.update": "Изменено блюдо",
  "dish.photo.replace": "Обновлено фото", "dish.photo.remove": "Удалено фото",
  "visitor.block": "Посетитель заблокирован", "visitor.unblock": "Посетитель разблокирован",
  hide: "Отзыв скрыт", restore: "Отзыв восстановлен", remove: "Отзыв удалён",
};
const auditEntities: Record<string, string> = {
  dish: "Блюдо", category: "Категория", visitor: "Посетитель", review: "Отзыв",
  ingredient: "Ингредиент", ingredient_category: "Категория продуктов", allergen: "Аллерген",
  quality_issue: "Проблема", quality_category: "Категория проблем", quality_action: "Мероприятие",
};
for (const [key,label] of Object.entries(auditEntities)) {
  auditActions[key+".create"] ??= label + " · создание";
  auditActions[key+".update"] ??= label + " · изменение";
  auditActions[key+".delete"] ??= label + " · удаление";
}

export function AdminRecords({ visitors }: { visitors: boolean }) {
  const [entity, setEntity] = useState("");
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [since, setSince] = useState("");
  const endpoint = visitors ? "/admin/visitors" : "/admin/audit";
  const { page, setPage, result, error, reload } = usePagedList<Visitor | AuditEvent>(
    endpoint, { entity, since, q: query, status },
  );

  return <section>
    <h2>{visitors ? "Посетители" : "Журнал действий"}</h2>
    {visitors ? <div className="filters visitor-filters">
      <label>Имя или логин<input type="search" maxLength={120} value={query} onChange={e => {setQuery(e.target.value); setPage(1);}} /></label>
      <Select label="Статус посетителя" value={status} onChange={value => {setStatus(value); setPage(1);}} options={[{value:"",label:"Все"},{value:"active",label:"Активные"},{value:"blocked",label:"Заблокированные"}]} />
    </div> : <div className="filters audit-filters"><div className="field-label">С даты (МСК)<DatePicker label="С даты (МСК)" value={since} onChange={value => { setSince(value); setPage(1); }} /></div>
      <div className="field-label">Объект<Select label="Объект журнала" value={entity} onChange={value => { setEntity(value); setPage(1); }}
        options={[{ value: "", label: "Все" }, ...Object.entries(auditEntities).map(([value, label]) => ({ value, label }))]} /></div></div>}
    {error && <p role="alert">{error}</p>}
    {!result && !error && <p role="status">Загружаем…</p>}
    {result?.items.length === 0 && <p>Записей пока нет.</p>}
    <ul className="stack admin-records">
      {result?.items.map(item => <li key={item.id}>
        {"blocked" in item
          ? <VisitorStatus key={item.version} visitor={item} refresh={reload} />
          : <AuditRecord item={item} />}
      </li>)}
    </ul>
    <Pagination page={page} more={result?.has_more ?? false} change={setPage} />
  </section>;
}

function VisitorStatus({ visitor, refresh }: { visitor: Visitor; refresh: () => void }) {
  const [preset, setPreset] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [current, setCurrent] = useState(visitor);
  const [saved, setSaved] = useState(false);
  const desired = !visitor.blocked;
  const alreadyChanged = current.version !== visitor.version && current.blocked === desired;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || alreadyChanged || saved) return;
    setBusy(true);
    setError("");
    try {
      await json("/admin/visitors/" + visitor.id, "PATCH", {
        blocked: desired, reason: visitor.blocked || preset === "other" ? reason : preset, version: current.version,
      });
      setSaved(true);
      refresh();
    } catch (e) {
      if (e instanceof APIError && e.code === "stale_version") {
        const response = e.data as { visitor?: Pick<Visitor,"blocked"|"version"> } | undefined;
        const latest = response?.visitor;
        if (latest && typeof latest.blocked === "boolean" && Number.isInteger(latest.version) && latest.version > current.version) {
          setCurrent({ ...visitor, ...latest });
          return;
        }
      }
      setError(message(e));
    } finally { setBusy(false); }
  }

  return <>
    <div className="admin-record-heading">
      <div><strong>{visitor.name}</strong><small>{visitor.login}</small></div>
      <span className={current.blocked ? "admin-status is-muted" : "admin-status"}>{current.blocked ? "Заблокирован" : "Активен"}</span>
    </div>
    {alreadyChanged ? <div className="stack">
      <p role="status">{desired ? "Другой администратор уже заблокировал посетителя." : "Другой администратор уже разблокировал посетителя."}</p>
      {(!visitor.blocked && preset !== "other" ? preset : reason) && <p>Ваше пояснение: {!visitor.blocked && preset !== "other" ? preset : reason}</p>}
      <div className="actions"><button type="button" onClick={refresh}>Обновить список</button></div>
    </div> : <form className="stack narrow" onSubmit={submit}>
      {!visitor.blocked && <label>Причина<select required value={preset} onChange={event => setPreset(event.target.value)} disabled={busy || saved}>
        <option value="">Выберите причину</option><option>Спам</option><option>Оскорбления</option><option>Нарушение правил</option><option value="other">Другое</option>
      </select></label>}
      {(visitor.blocked || preset === "other") && <label>{visitor.blocked ? "Пояснение (необязательно)" : "Пояснение"}
        <input value={reason} onChange={event => setReason(event.target.value)} maxLength={250} required={!visitor.blocked} disabled={busy || saved} />
      </label>}
      {current.version !== visitor.version && <p role="status">Статус изменился после загрузки. Проверьте данные и повторите действие.</p>}
      {error && <p role="alert">{error}</p>}
      <button className={visitor.blocked ? "" : "admin-danger"} disabled={busy || saved || (!visitor.blocked && (!preset || (preset === "other" && !reason.trim())))}>
        {visitor.blocked ? "Разблокировать" : "Заблокировать"}
      </button>
    </form>}
  </>;
}

const auditDate = new Intl.DateTimeFormat("ru-RU", {
  dateStyle: "long", timeStyle: "short", timeZone: "Europe/Moscow",
});
const reviewStatuses: Record<string, string> = {
  new:"Новая", in_progress:"В работе", resolved:"Решена", planned:"Запланировано", done:"Выполнено",
  pending: "На проверке", published: "Опубликован", hidden: "Скрыт", removed: "Удалён",
};

function auditValue(field: string, value: string) {
  if (!value) return "—";
  if (field === "priority") return ({high:"Высокий",medium:"Средний",low:"Низкий"} as Record<string,string>)[value] ?? value;
  if (field === "unit") return ({g:"г",ml:"мл",pcs:"шт."} as Record<string,string>)[value] ?? value;
  if (field === "price" && Number.isFinite(Number(value))) return rubles.format(Number(value));
  if (field === "visible" && (value === "true" || value === "false")) return value === "true" ? "В меню" : "Снято с меню";
  if (field === "category_id") return "Категория №" + value;
  if (field === "status") return reviewStatuses[value] ?? value;
  if (field === "image_key") return "Фото прикреплено";
  return value;
}

function AuditRecord({ item }: { item: AuditEvent }) {
  const visible = item.field_changes?.visible?.after ?? item.details.visible;
  let title = auditActions[item.action] ?? "Действие с записью";
  if (item.action === "dish.visibility" && visible) {
    title = visible === "true" || visible.endsWith("→ true") ? "Блюдо возвращено в меню" : "Блюдо снято с меню";
  }
  const details = Object.entries(item.details).filter(([field, value]) => field !== "reason" && value);
  return <>
    <div className="admin-record-heading">
      <strong>{title}{item.entity_name && " «" + item.entity_name + "»"}</strong>
      <time dateTime={item.created_at}>{auditDate.format(new Date(item.created_at))} МСК</time>
    </div>
    <small>{!item.entity_name && (auditEntities[item.entity_type] ?? "Объект") + " №" + item.entity_id + " · "}
      {item.actor_name || "Администратор №" + item.actor_id}</small>
    {item.details.reason && <p className="audit-reason"><strong>Причина</strong> {item.details.reason}</p>}
    {details.length > 0 && <details className="audit-details">
      <summary>Что изменилось</summary>
      <dl>{details.map(([field, value]) => {
        const change = item.field_changes?.[field];
        const parts = value.split(" → ");
        const before = change?.before ?? parts[0];
        const after = change?.after ?? (parts.length === 2 ? parts[1] : undefined);
        let rendered = auditValue(field, value);
        if (after !== undefined) rendered = auditValue(field, before) + " → " + auditValue(field, after);
        if (field === "image_key" && after && before) rendered = "Фото заменено";
        return <div key={field}><dt>{auditFields[field] ?? field}</dt><dd>{rendered}</dd></div>;
      })}</dl>
    </details>}
  </>;
}
