import { useEffect, useRef, useState, type ReactNode } from "react";
import { api, json, message, type Category, APIError } from "../api/client";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { Select } from "../components/Select";

export type Entry = Category & { description: string };
export type Save = (resource: string, current: Category | undefined, values?: object) => Promise<number | undefined>;

const fieldNames: Record<string, string> = {
  name: "Название",
  description: "Описание",
  status: "Статус",
  priority: "Приоритет",
  result: "Результат",
  deadline: "Срок",
  unit: "Единица",
  category_id: "Категория",
  dish_id: "Блюдо",
};

export function useDetail<T extends { id: number }>(path: string, id: number, revision: number) {
  const [record, setRecord] = useState<T>();
  const [error, setError] = useState("");
  useEffect(() => {
    setError("");
    if (!id) {
      setRecord(undefined);
      return;
    }
    const ctrl = new AbortController();
    api<T>(path, { signal: ctrl.signal })
      .then((d) => {
        if (!ctrl.signal.aborted) setRecord(d);
      })
      .catch((e) => {
        if (!ctrl.signal.aborted) setError(message(e));
      });
    return () => ctrl.abort();
  }, [path, id, revision]);
  return { record: record?.id === id ? record : undefined, error };
}

export function useLeaveWarning(dirty: boolean) {
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = true;
    };
    const leave = (e: Event) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    window.addEventListener("reviews-check-drafts", leave);
    return () => {
      window.removeEventListener("beforeunload", warn);
      window.removeEventListener("reviews-check-drafts", leave);
    };
  }, [dirty]);
}

export function useManagement<T>(path: string, active: boolean, changed?: () => void) {
  const [data, setData] = useState<T>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const alert = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (error) alert.current?.scrollIntoView({ block: "nearest" });
  }, [error]);
  const [conflict, setConflict] = useState<{
    resource: string;
    id: number;
    latest: Category;
    fields: string[];
    accepted: boolean;
  }>();
  const [recipeReset, resetRecipe] = useState(0);
  const [revision, refresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    api<T>(path, { signal: controller.signal })
      .then((result) => {
        if (!controller.signal.aborted) setData(result);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(message(e));
      });
    return () => controller.abort();
  }, [path, revision, active]);

  const save: Save = async (resource, current, values) => {
    if (busy || (conflict && !conflict.accepted && current?.id === conflict.id && resource === conflict.resource)) return;
    setBusy(true);
    setError("");
    setNotice("");
    const endpoint =
      resource === "recipes" && current
        ? "/admin/dishes/" + current.id + "/recipe"
        : "/admin/" + resource + (current ? "/" + current.id : "");
    try {
      let id = 0;
      if (values) {
        const saved = await json<{ id: number }>(endpoint, current ? "PUT" : "POST", {
          version:
            conflict?.accepted && conflict.resource === resource && conflict.id === current?.id
              ? conflict.latest.version
              : current?.version,
          ...values,
        });
        id = saved.id;
      } else if (current) {
        await api(endpoint + "?version=" + current.version, { method: "DELETE" });
      }
      setConflict(undefined);
      changed?.();
      setNotice(values ? "Изменения сохранены" : "Запись удалена");
      refresh((n) => n + 1);
      return id;
    } catch (e) {
      setError(message(e));
      if (current && values && e instanceof APIError && e.code === "stale_version") {
        try {
          const latest = await api<Category & Record<string, unknown>>(endpoint);
          const fields = Object.entries(latest)
            .filter(
              ([key, v]) =>
                key !== "id" && key !== "version" && typeof v !== "object" && (current as Record<string, unknown>)[key] !== v
            )
            .map(([key, v]) => (fieldNames[key] ?? key) + " — " + String(v));
          if (Array.isArray(latest.recipe)) {
            fields.push(
              "Состав — " +
                (latest.recipe
                  .map(
                    (i) =>
                      i.name + " " + i.quantity + " " + ({ g: "г", ml: "мл", pcs: "шт." } as Record<string, string>)[i.unit]
                  )
                  .join(", ") || "пусто")
            );
          }
          if (Array.isArray(latest.allergen_ids))
            fields.push("ID аллергенов — " + (latest.allergen_ids.join(", ") || "нет"));
          if (Array.isArray(latest.reviews))
            fields.push("Связанные отзывы — " + (latest.reviews.map((r) => "№" + r.id).join(", ") || "нет"));
          setConflict({ resource, id: current.id, latest, fields, accepted: false });
        } catch {
          setError("Запись недоступна. Ваш ввод сохранён в форме.");
        }
      }
    } finally {
      setBusy(false);
    }
  };

  function clear() {
    setError("");
    setNotice("");
    setConflict(undefined);
  }
  const feedback =
    conflict && !conflict.accepted ? (
      <div className="stack" role="alert">
        <strong>Запись изменена. Ваш ввод остался в форме.</strong>
        <div>На сервере сейчас {conflict.fields.join(", ") || conflict.latest.name}</div>
        <button
          type="button"
          onClick={() => {
            setConflict({ ...conflict, accepted: true });
            setError("");
            setNotice("Проверьте поля и сохраните ещё раз. Введённые значения заменят данные на сервере.");
          }}
        >
          Продолжить с моими значениями
        </button>
        <button
          type="button"
          onClick={() => {
            if (window.confirm("Заменить черновик серверными данными?")) {
              if (conflict.resource === "recipes") resetRecipe((n) => n + 1);
              clear();
              refresh((n) => n + 1);
            }
          }}
        >
          Загрузить серверную версию
        </button>
      </div>
    ) : error ? (
      <div className="actions">
        <p ref={alert} role="alert">
          {error}
        </p>
        <button
          type="button"
          onClick={() => {
            clear();
            refresh((n) => n + 1);
          }}
        >
          Обновить данные
        </button>
      </div>
    ) : notice ? (
      <p role="status">{notice}</p>
    ) : !data ? (
      <p role="status">Загружаем…</p>
    ) : null;
  return { data, busy, save, feedback, clear, revision, recipeReset };
}

export function Choice({
  label,
  value,
  options,
  change,
  placeholder,
  disabled,
}: {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  change: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
}) {
  return (
    <div className="field-label">
      {label}
      <Select
        disabled={disabled}
        label={label}
        value={value}
        onChange={change}
        options={placeholder ? [{ value: "", label: placeholder }, ...options] : options}
      />
    </div>
  );
}

export const choices = (items: { id: number; name: string }[]) =>
  items.map((item) => ({ value: String(item.id), label: item.name }));
export const labels = (items: Record<string, string>) => Object.entries(items).map(([value, label]) => ({ value, label }));

export function Controls({
  current,
  saveLabel,
  remove,
  cancel,
}: {
  current?: Category;
  saveLabel: string;
  remove: () => void;
  cancel?: () => void;
}) {
  const [confirm, setConfirm] = useState(false);
  return (
    <div className="actions">
      <button className="admin-primary">{saveLabel}</button>
      {cancel && (
        <button type="button" onClick={cancel}>
          Отмена
        </button>
      )}
      {current && (
        <button type="button" className="admin-danger" onClick={() => setConfirm(true)}>
          Удалить
        </button>
      )}
      {confirm && current && (
        <ConfirmDialog
          title="Удалить запись?"
          text={"«" + current.name + "». Это действие нельзя отменить."}
          cancel={() => setConfirm(false)}
          confirm={() => {
            setConfirm(false);
            remove();
          }}
        />
      )}
    </div>
  );
}

export function Index<T extends { id: number; name: string }>({
  title,
  items,
  selected,
  select,
  add,
  detail,
  children,
  paging,
  search,
}: {
  title: string;
  items: T[];
  selected: number;
  select: (id: number) => void;
  add?: string;
  detail?: (item: T) => ReactNode;
  children: ReactNode;
  paging?: ReactNode;
  search?: (q: string) => void;
}) {
  const [query, setQuery] = useState("");
  const filtered = search ? items : items.filter((item) => item.name.toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <div className="admin-catalog">
      <section className="admin-index">
        <div className="admin-section-heading">
          <h2>{title}</h2>
          {add && (
            <button type="button" onClick={() => select(0)}>
              + {add}
            </button>
          )}
        </div>
        <input
          type="search"
          aria-label={"Поиск · " + title}
          placeholder="Поиск по названию"
          value={query}
          maxLength={120}
          onChange={(e) => {
            setQuery(e.target.value);
            search?.(e.target.value);
          }}
        />
        <ul className="admin-dish-list">
          {filtered.map((item) => (
            <li key={item.id}>
              <button type="button" aria-pressed={selected === item.id} onClick={() => select(item.id)}>
                <span>
                  <strong>{item.name}</strong>
                  {detail && <small>{detail(item)}</small>}
                </span>
              </button>
            </li>
          ))}
        </ul>
        {!filtered.length && <p>{query ? "Совпадений нет." : "Пока нет записей."}</p>}
        {paging}
      </section>
      <section className="admin-editor">{children}</section>
    </div>
  );
}

export function Directory({
  items,
  title,
  resource,
  save,
  dirty,
  setDirty,
}: {
  items: Entry[];
  title: string;
  resource: string;
  save: Save;
  dirty: boolean;
  setDirty: (v: boolean) => void;
}) {
  const [id, select] = useState(0);
  const current = items.find((row) => row.id === id);
  const [count, reset] = useState(0);
  async function submit(values?: object) {
    const saved = await save(resource, current, values);
    if (saved !== undefined) {
      setDirty(false);
      select(saved);
      reset((n) => n + 1);
    }
  }
  return (
    <Index
      title={title}
      items={items}
      selected={id}
      select={(next) => {
        if (id !== next && (!dirty || window.confirm("Сбросить изменения справочника?"))) {
          setDirty(false);
          select(next);
        }
      }}
      add="Добавить"
    >
      <form
        className="stack"
        onChange={() => setDirty(true)}
        key={[id, current?.version, count].join("-")}
        onSubmit={(e) => {
          e.preventDefault();
          const fields = new FormData(e.currentTarget);
          void submit({ name: fields.get("name"), description: fields.get("description") });
        }}
      >
        <h2>{current ? "Редактирование" : "Новая запись"}</h2>
        <label>
          Название
          <input name="name" required maxLength={100} defaultValue={current?.name} />
        </label>
        <label>
          Описание
          <textarea name="description" rows={3} maxLength={1500} defaultValue={current?.description} />
        </label>
        <Controls current={current} saveLabel="Сохранить" remove={() => void submit()} />
      </form>
    </Index>
  );
}
