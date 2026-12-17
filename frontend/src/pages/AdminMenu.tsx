import { useEffect, useState, type FormEvent } from "react";
import { api, APIError, json, message, type Category, type Dish, type Page } from "../api/client";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { Select } from "../components/Select";
import { rubles } from "../currency";
import { Pagination } from "./Pagination";

import { RecipeEditor, recipeInput, type Line } from "./Recipes";
import { useLeaveWarning } from "./Management";

const dishFields = {
  category_id: "Категория", name: "Название", description: "Описание", ingredients: "Состав",
  price: "Цена", portion: "Размер порции", unit: "Единица порции", aliases: "Другие названия",
};

function dishForm(dish?: Dish) {
  return {
    category_id: String(dish?.category_id ?? ""), name: dish?.name ?? "", description: dish?.description ?? "",
    ingredients: dish?.ingredients ?? "", recipe: [] as Line[], price: dish?.price ?? "", portion: dish?.portion ?? "",
    unit: dish?.unit ?? "g", aliases: dish?.aliases.join("\n") ?? "",
  };
}

type MenuTab = "dishes" | "categories";
type SaveCatalog = (action: () => Promise<void>, onError?: (error: unknown) => void) => Promise<void>;
type DishField = keyof typeof dishFields;
const editableDishFields = Object.keys(dishFields) as DishField[];
type DishConflict = { field: DishField; latest: string; draft: string };
type DishRefresh = { id: string | number; mode: "open" | "replace" | "merge"; creationKey?: string };
type DishCreation = { key: string; draft: ReturnType<typeof dishForm>; id?: number };

function readDishCreation(storageKey: string): DishCreation | undefined {
  try {
    const saved = JSON.parse(sessionStorage.getItem(storageKey) ?? "null") as Partial<DishCreation> | null;
    if (!saved || typeof saved.key !== "string") return;
    const { key, draft, id } = saved;
    if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(key)) return;
    if (!draft || !editableDishFields.every(field => typeof draft[field] === "string")) return;
    if (id !== undefined && (!Number.isSafeInteger(id) || id < 1)) return;
    return { key, draft:{...draft,recipe:draft.recipe??[]}, id };
  } catch { return undefined; }
}

function persistDishCreation(storageKey: string, operation?: DishCreation, expectedKey?: string) {
  try {
    if (expectedKey && readDishCreation(storageKey)?.key !== expectedKey) return;
    if (operation) sessionStorage.setItem(storageKey, JSON.stringify(operation));
    else sessionStorage.removeItem(storageKey);
  } catch { /* The active form still supports retries when storage is disabled. */ }
}

export function AdminMenu({ adminID, editorDish, revisionKey, openRecipe }: { adminID: number; editorDish: string; revisionKey: number; openRecipe: (id:number)=>void }) {
  const storageKey = "review-breaker:dish-create:" + adminID;
  const [restored] = useState(() => editorDish ? undefined : readDishCreation(storageKey));
  const [tab, setTab] = useState<MenuTab>("dishes");
  const [search, setSearch] = useState("");
  const [filterCategory, setFilterCategory] = useState("");
  const [visibility, setVisibility] = useState("");
  const [photoError, setPhotoError] = useState("");
  const [photoName, setPhotoName] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [categories, setCategories] = useState<Category[]>([]);
  const [dishes, setDishes] = useState<Page<Dish>>();
  const [dish, setDish] = useState<Dish>();
  const [draft, setDraft] = useState(() => restored?.draft ?? dishForm());
  const [conflicts, setConflicts] = useState<DishConflict[]>([]);
  const [stale, setStale] = useState(false);
  const [opening, setOpening] = useState(!!editorDish);
  const [pendingRead, setPendingRead] = useState<DishRefresh | undefined>(() => restored?.id
    ? { id: restored.id, mode: "replace", creationKey: restored.key } : undefined);
  const [detailError, setDetailError] = useState("");
  const [uncertainCreate, setUncertainCreate] = useState(restored?.id ? undefined : restored?.key);
  const [discardDraft, setDiscardDraft] = useState<() => void>();
  const [page, setPage] = useState(1);
  const [revision, reload] = useState(0);
  const [error, setError] = useState(restored && !restored.id ? "Создание блюда не подтверждено. Проверьте результат повторной отправкой." : "");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const original = dishForm(dish);
  const dirty = !!draft.recipe.length || editableDishFields.some(field => draft[field] !== original[field]);

  useLeaveWarning(dirty || !!uncertainCreate || !!photoName);
  function selectDish(next?: Dish) {
    const creationKey = uncertainCreate ?? pendingRead?.creationKey;
    if (creationKey) persistDishCreation(storageKey, undefined, creationKey);
    setPendingRead(undefined);
    setDetailError("");
    setUncertainCreate(undefined);
    setDish(next);
    setDraft(dishForm(next));
    setStale(false);
    setConflicts([]);
    setPhotoError("");
    setPhotoName("");
    setError("");
  }

  function leaveDraft(action: () => void) {
    if (uncertainCreate || (dirty && pendingRead?.mode !== "replace") || conflicts.length || photoName) setDiscardDraft(() => action);
    else action();
  }

  function conflictValue(field: DishField, value: string) {
    if (field === "category_id") return categories.find(item => String(item.id) === value)?.name ?? value;
    if (field === "unit") return value === "ml" ? "мл" : "г";
    return value || "пусто";
  }

  function editField(field: DishField, value: string) {
    setDraft(current => ({ ...current, [field]: value }));
    setConflicts(current => current.filter(conflict => conflict.field !== field));
  }

  useEffect(() => {
    if (!editorDish) { setOpening(false); return; }
    if (!/^[1-9]\d*$/.test(editorDish)) {
      setError("Неверный номер блюда");
      setOpening(false);
      return;
    }
    const c = new AbortController();
    api<Dish>("/admin/dishes/" + editorDish, { signal: c.signal })
      .then(next => { if (!c.signal.aborted) selectDish(next); })
      .catch(e => {
        if (c.signal.aborted) return;
        setDetailError(message(e));
        setPendingRead({ id: editorDish, mode: "open" });
      })
      .finally(() => { if (!c.signal.aborted) setOpening(false); });
    return () => c.abort();
  }, [editorDish]);

  useEffect(() => {
    const c = new AbortController();
    const filters = new URLSearchParams({ page: String(page), q: search, category: filterCategory, visibility });
    Promise.all([
      api<Category[]>("/categories", { signal: c.signal }),
      api<Page<Dish>>("/admin/dishes?" + filters, { signal: c.signal }),
    ]).then(([categories, dishes]) => {
      if (c.signal.aborted) return;
      setCategories(categories);
      if (page > 1 && !dishes.items.length) setPage(page - 1);
      else setDishes(dishes);
    }).catch(e => { if (!c.signal.aborted) setError(message(e)); });
    return () => c.abort();
  }, [page, revision, search, filterCategory, visibility, revisionKey]);

  useEffect(() => {
    if (!revisionKey || !dish || dirty || busy || pendingRead || photoName || conflicts.length) return;
    const c = new AbortController();
    api<Dish>("/admin/dishes/" + dish.id, { signal: c.signal })
      .then(next => { if (!c.signal.aborted) selectDish(next); })
      .catch(e => { if (!c.signal.aborted) setError(message(e)); });
    return () => c.abort();
  }, [revisionKey, dish?.id, dirty, busy, pendingRead, photoName, conflicts.length]);

  function reportDishError(error: unknown, show = setError) {
    if (dish && error instanceof APIError && error.code === "stale_version") setStale(true);
    show(message(error));
  }

  const reportPhotoError = (error: unknown) => reportDishError(error, setPhotoError);

  const save: SaveCatalog = async (action, onError = reportDishError) => {
    setBusy(true);
    setNotice("");
    setError("");
    setPhotoError("");
    try {
      await action();
      reload(n => n + 1);
      setNotice("Изменения сохранены");
    } catch (e) { onError(e); }
    finally { setBusy(false); }
  };

  function mergeDish(latest: Dish) {
    const current = dishForm(latest);
    const merged = { ...current };
    const overlaps: DishConflict[] = [];
    for (const field of editableDishFields) {
      if (draft[field] === original[field]) continue;
      merged[field] = draft[field];
      if (current[field] !== original[field] && current[field] !== draft[field]) {
        overlaps.push({ field, latest: current[field], draft: draft[field] });
      }
    }
    setDraft(merged);
    setDish(latest);
    setConflicts(overlaps);
    setStale(false);
    setPhotoError("");
  }

  async function reloadDish(selected: Dish) {
    setBusy(true);
    setError("");
    try {
      mergeDish(await api<Dish>("/admin/dishes/" + selected.id));
      setNotice("Актуальная версия загружена. Проверьте поля и сохраните черновик.");
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  async function refreshDish(read: DishRefresh) {
    setPendingRead(read);
    setDetailError("");
    try {
      const latest = await api<Dish>("/admin/dishes/" + read.id);
      if (read.mode === "merge") mergeDish(latest);
      else {
        setDish(latest);
        setDraft(dishForm(latest));
        setConflicts([]);
        setStale(false);
      }
      if (read.creationKey) persistDishCreation(storageKey, undefined, read.creationKey);
      setPendingRead(undefined);
    } catch (e) { setDetailError(message(e)); }
  }

  async function retryDishRead(read: DishRefresh) {
    setBusy(true);
    try { await refreshDish(read); }
    finally { setBusy(false); }
  }

  function saveDish(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (stale || conflicts.length || busy || opening || pendingRead) return;

    const existing = !dish && !uncertainCreate ? readDishCreation(storageKey) : undefined;
    if (existing) {
      setDraft(existing.draft);
      if (existing.id) setPendingRead({ id: existing.id, mode: "replace", creationKey: existing.key });
      else setUncertainCreate(existing.key);
      setError("Сначала завершите предыдущую операцию создания блюда.");
      return;
    }

    const portion = draft.portion.trim();
    const input = {
      version: dish?.version,
      category_id: Number(draft.category_id), name: draft.name, description: draft.description,
      recipe: dish ? undefined : recipeInput(draft.recipe), price: draft.price.trim().replace(",", "."),
      portion: portion.replace(",", ".") || null, unit: portion ? draft.unit : null,
      aliases: draft.aliases.split("\n").map(alias => alias.trim()).filter(Boolean),
    };
    if (dish) {
      void save(async () => {
        const { id } = await json<{ id: number }>("/admin/dishes/" + dish.id, "PUT", input);
        await refreshDish({ id, mode: "replace" });
      });
      return;
    }
    void save(async () => {
      const key = uncertainCreate ?? crypto.randomUUID();
      persistDishCreation(storageKey, { key, draft });
      let result: { id: number };
      try {
        result = await json<{ id: number }>("/admin/dishes", "POST", input, { "Idempotency-Key": key });
      } catch (e) {
        if (!(e instanceof APIError) || e.status >= 500 || e.status === 408) {
          setUncertainCreate(key);
          throw new Error("Сервер не подтвердил создание блюда. Проверьте результат повторной отправкой.");
        }
        if (!uncertainCreate) persistDishCreation(storageKey, undefined, key);
        throw e;
      }
      persistDishCreation(storageKey, { key, draft, id: result.id });
      setUncertainCreate(undefined);
      await refreshDish({ id: result.id, mode: "replace", creationKey: key });
    });
  }

  function upload(event: FormEvent<HTMLFormElement>, selected: Dish) {
    event.preventDefault();
    const form = event.currentTarget;
    const file = new FormData(form).get("photo");
    if (busy || pendingRead || !(file instanceof File) || file.size === 0) return;
    void save(async () => {
      await api("/admin/dishes/" + selected.id + "/photo?version=" + selected.version, { method: "PUT", body: file });
      form.reset();
      setPhotoName("");
      await refreshDish({ id: selected.id, mode: "merge" });
    }, reportPhotoError);
  }

  function removePhoto(selected: Dish) {
    void save(async () => {
      await api("/admin/dishes/" + selected.id + "/photo?version=" + selected.version, { method: "DELETE" });
      await refreshDish({ id: selected.id, mode: "merge" });
    }, reportPhotoError);
  }

  function toggleVisibility(selected: Dish) {
    void save(async () => {
      await json("/admin/dishes/" + selected.id + "/visibility", "PATCH", {
        version: selected.version, visible: !selected.visible,
      });
      await refreshDish({ id: selected.id, mode: "merge" });
    });
  }

  function deleteDish() {
    setConfirmDelete(false);
    if (!dish) return;
    void save(async () => {
      await api("/admin/dishes/" + dish.id + "?version=" + dish.version, { method: "DELETE" });
      selectDish();
      setPage(1);
    });
  }

  if (tab === "categories") {
    return <CategoryEditor categories={categories} setCategories={setCategories} error={error} setError={setError}
      notice={notice} busy={busy} setBusy={setBusy} save={save}
      close={() => {
        setError("");
        setTab("dishes");
      }}
      removed={id => {
        if (filterCategory !== String(id)) return;
        setFilterCategory("");
        setPage(1);
      }} />;
  }

  const dishLocked = busy || !!pendingRead;
  const fieldsLocked = dishLocked || !!uncertainCreate;

  return <>
    {error && <p role="alert">{error}</p>}
    {notice && !(pendingRead && detailError) && <p role="status">{notice}</p>}
    <MenuTabs tab="dishes" busy={busy} change={next => {
      if (next === "categories") leaveDraft(() => {
        selectDish();
        setTab(next);
      });
    }} />
    <div className="admin-catalog">
      <section className="admin-index" aria-labelledby="admin-dishes">
        <h2 id="admin-dishes">Блюда</h2>
        <div className="stack">
          <label>Поиск блюда<input type="search" maxLength={120} value={search} onChange={e => {setSearch(e.target.value); setPage(1);}} /></label>
          <Select label="Категория списка блюд" value={filterCategory} onChange={value => {setFilterCategory(value); setPage(1);}}
            options={[{value:"",label:"Все категории"},...categories.map(c=>({value:String(c.id),label:c.name}))]} />
          <Select label="Видимость блюда" value={visibility} onChange={value => {setVisibility(value); setPage(1);}}
            options={[{value:"",label:"Все блюда"},{value:"visible",label:"В меню"},{value:"hidden",label:"Сняты с меню"}]} />
        </div>
        <ul className="admin-dish-list">{dishes?.items.map(d => <li key={d.id}>
          <button type="button" disabled={busy || opening} aria-pressed={dish?.id === d.id} onClick={() => { if (d.id !== dish?.id) leaveDraft(() => selectDish(d)); }}>
            {d.photo ? <img src={d.photo} alt="" loading="lazy" /> : <span className="admin-dish-placeholder" aria-hidden="true" />}
            <span><strong>{d.name}</strong><small>{rubles.format(Number(d.price))}{!d.visible && " · Снято с меню"}</small></span>
          </button>
        </li>)}</ul>
        <Pagination page={page} more={dishes?.has_more ?? false} change={setPage} />
      </section>
      <section className="admin-editor" aria-labelledby="admin-dish-form">
        <div className="admin-section-heading">
          <h2 id="admin-dish-form">{opening ? "Загрузка блюда…" : dish ? dish.name : pendingRead ? "Карточка блюда" : "Новое блюдо"}</h2>
          {(dish || pendingRead || uncertainCreate) && <button type="button" disabled={busy} onClick={() => leaveDraft(() => selectDish())}>Новое блюдо</button>}
        </div>
        {pendingRead && (detailError || !busy) && <div className="stack dish-conflicts">
          {detailError ? <p role="alert">{pendingRead.mode !== "open" && "Изменения сохранены. "}Не удалось загрузить карточку: {detailError}</p>
            : <p role="status">Блюдо создано. Загрузите сохранённую карточку.</p>}
          <div className="actions"><button type="button" disabled={busy} onClick={() => void retryDishRead(pendingRead)}>Обновить карточку</button></div>
        </div>}
        {dish && stale && !pendingRead && <div className="actions dish-conflicts">
          <button type="button" disabled={busy} onClick={() => void reloadDish(dish)}>Загрузить актуальную версию</button>
        </div>}
        {conflicts.length > 0 && <div className="stack dish-conflicts">
          <p>Другой администратор изменил те же поля. Выберите значение для каждого поля.</p>
          {conflicts.map(({ field, latest, draft: mine }) => <fieldset key={field} className="stack">
            <legend>{dishFields[field]}</legend>
            <div className="actions">
              <button type="button" onClick={() => editField(field, latest)}>Текущее: {conflictValue(field, latest)}</button>
              <button type="button" onClick={() => editField(field, mine)}>Моё: {conflictValue(field, mine)}</button>
            </div>
          </fieldset>)}
        </div>}
        {!opening && pendingRead?.mode !== "open" && <form className="stack" onSubmit={saveDish}>
          <DishFields draft={draft} categories={categories} disabled={fieldsLocked} editField={editField}
            recipe={dish ? <div className="stack">
              <strong>Состав</strong><span>{draft.ingredients || "Ингредиенты не добавлены"}</span>
              <div className="actions"><button type="button" disabled={fieldsLocked || dirty} onClick={() => openRecipe(dish.id)}>Открыть рецептуру</button>
                {dirty && <small>Сначала сохраните изменения блюда.</small>}</div>
            </div> : <RecipeEditor revision={revisionKey} lines={draft.recipe} disabled={fieldsLocked} change={recipe=>setDraft(old=>({...old,recipe}))} />} />
          <button className="admin-primary" disabled={busy || opening || !!pendingRead || stale || conflicts.length > 0 || (!uncertainCreate && !categories.length)}>{uncertainCreate ? "Проверить создание" : "Сохранить блюдо"}</button>
        </form>}
        {dish && <div className="admin-photo">
          {dish.photo && <img className="dish-photo" src={dish.photo} alt={dish.name} />}
          <form key={dish.id} className="stack narrow" onSubmit={event => upload(event, dish)}>
            <div className="stack photo-picker">
              <strong>Фото блюда</strong>
              <label className="photo-file">
                <input type="file" name="photo" aria-label="Выбрать фото блюда" aria-describedby={photoError ? "photo-error" : "photo-limits"}
                  accept="image/jpeg,image/png" required disabled={dishLocked} onChange={event => {
                    setPhotoName(event.target.files?.[0]?.name ?? "");
                    setPhotoError("");
                  }} />
                <span className="photo-file-button" aria-hidden="true">Выбрать файл</span>
                {photoName && <span className="photo-file-name" aria-hidden="true" title={photoName}>{photoName}</span>}
              </label>
              <small id="photo-limits">JPEG или PNG · до 5 МБ · до 4096 × 4096 пикселей</small>
              {photoError && <p className="photo-error" id="photo-error" role="alert">{photoError}</p>}
            </div>
            <div className="actions">
              <button disabled={dishLocked || !photoName}>Загрузить фото</button>
              {dish.photo && <button type="button" className="admin-danger" disabled={dishLocked} onClick={() => removePhoto(dish)}>Удалить фото</button>}
            </div>
          </form>
        </div>}
        {dish && <div className="actions admin-dish-actions">
          <button type="button" disabled={dishLocked} onClick={() => toggleVisibility(dish)}>{dish.visible ? "Снять с меню" : "Вернуть в меню"}</button>
          <button type="button" className="admin-danger" disabled={dishLocked} onClick={() => setConfirmDelete(true)}>Удалить блюдо</button>
        </div>}
      </section>
    </div>
    {discardDraft && <ConfirmDialog title="Сбросить черновик?" text={uncertainCreate ? "Блюдо могло сохраниться. Проверьте список перед созданием новой записи." : "Несохранённые изменения в редакторе будут потеряны."} cancel={() => setDiscardDraft(undefined)} confirm={() => { setDiscardDraft(undefined); discardDraft(); }} />}
    {confirmDelete && <ConfirmDialog title="Удалить блюдо?" text="Удалить можно только блюдо без отзывов и проблем качества."
      cancel={() => setConfirmDelete(false)} confirm={deleteDish} />}
  </>;
}

function DishFields({ draft, categories, disabled, editField, recipe }: {
  recipe?: React.ReactNode;
  draft: ReturnType<typeof dishForm>;
  categories: Category[];
  disabled: boolean;
  editField: (field: DishField, value: string) => void;
}) {
  return <>
    <div className="admin-field-row">
      <div className="field-label">Категория<Select label="Категория блюда" name="category" value={draft.category_id} onChange={value => editField("category_id", value)} disabled={disabled} required
        options={[{ value: "", label: "Выберите категорию", disabled: true }, ...categories.map(c => ({ value: String(c.id), label: c.name }))]} /></div>
      <label>Название<input name="name" value={draft.name} disabled={disabled} onChange={e => editField("name", e.target.value)} maxLength={120} required /></label>
    </div>
    <label>Описание<textarea name="description" rows={3} value={draft.description} disabled={disabled} onChange={e => editField("description", e.target.value)} /></label>
    {recipe}
    <div className="admin-field-row">
      <label>Цена, ₽<input name="price" inputMode="decimal" value={draft.price} disabled={disabled} onChange={e => editField("price", e.target.value)} required /></label>
      <label>Размер порции<input name="portion" inputMode="decimal" value={draft.portion} disabled={disabled} onChange={e => editField("portion", e.target.value)} /></label>
      <div className="field-label">Единица<Select label="Единица порции" name="unit" value={draft.unit} disabled={disabled} onChange={value => editField("unit", value)} options={[{ value: "g", label: "г" }, { value: "ml", label: "мл" }]} /></div>
    </div>
    <label>Другие названия для поиска, каждое с новой строки (например, «творожники»)<textarea name="aliases" value={draft.aliases} disabled={disabled} onChange={e => editField("aliases", e.target.value)} /></label>
  </>;
}

function MenuTabs({ tab, busy, change }: { tab: MenuTab; busy: boolean; change: (tab: MenuTab) => void }) {
  return <div className="actions admin-menu-tabs" role="group" aria-label="Управление меню">
    <button type="button" aria-pressed={tab === "dishes"} disabled={busy} onClick={() => change("dishes")}>Блюда</button>
    <button type="button" aria-pressed={tab === "categories"} disabled={busy} onClick={() => change("categories")}>Категории</button>
  </div>;
}

function CategoryEditor({ categories, setCategories, error, setError, notice, busy, setBusy, save, close, removed }: {
  categories: Category[];
  setCategories: (categories: Category[]) => void;
  error: string;
  setError: (message: string) => void;
  notice: string;
  busy: boolean;
  setBusy: (busy: boolean) => void;
  save: SaveCatalog;
  close: () => void;
  removed: (id: number) => void;
}) {
  const [category, setCategory] = useState<Category>();
  const [name, setName] = useState("");
  const [stale, setStale] = useState(false);
  const [needsChoice, setNeedsChoice] = useState(false);
  const [discardDraft, setDiscardDraft] = useState<() => void>();
  const [confirmDelete, setConfirmDelete] = useState(false);

  useLeaveWarning(name !== (category?.name ?? ""));

  function select(next?: Category) {
    setCategory(next);
    setName(next?.name ?? "");
    setStale(false);
    setNeedsChoice(false);
    setError("");
  }

  function leave(action: () => void) {
    if (name !== (category?.name ?? "")) setDiscardDraft(() => action);
    else action();
  }

  function reportCategoryError(error: unknown) {
    if (error instanceof APIError && (error.code === "stale_version" || (error.status === 404 && category))) setStale(true);
    setError(message(error));
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || stale || needsChoice) return;
    const endpoint = category ? "/admin/categories/" + category.id : "/admin/categories";
    void save(async () => {
      await json(endpoint, category ? "PUT" : "POST", { name, version: category?.version });
      select();
    }, reportCategoryError);
  }

  function deleteCategory() {
    setConfirmDelete(false);
    if (!category) return;
    void save(async () => {
      await api("/admin/categories/" + category.id + "?version=" + category.version, { method: "DELETE" });
      select();
      removed(category.id);
    }, reportCategoryError);
  }

  async function reload(selected: Category) {
    setBusy(true);
    setError("");
    try {
      const current = await api<Category[]>("/categories");
      setCategories(current);
      const latest = current.find(item => item.id === selected.id);
      if (!latest) {
        setError("Категория удалена. Можно сохранить черновик как новую категорию.");
        setCategory(undefined);
      } else {
        const renamed = name !== selected.name;
        if (!renamed) setName(latest.name);
        setNeedsChoice(renamed && selected.name !== latest.name && name !== latest.name);
        setCategory(latest);
      }
      setStale(false);
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  return <>
    {error && <p role="alert">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    <MenuTabs tab="categories" busy={busy} change={tab => { if (tab === "dishes") leave(close); }} />
    <section aria-labelledby="admin-categories">
      <h2 id="admin-categories">Категории</h2>
      <ul className="admin-category-list">{categories.map(item => <li key={item.id}>
        <button type="button" disabled={busy} aria-pressed={category?.id === item.id}
          onClick={() => { if (category?.id !== item.id) leave(() => select(item)); }}>{item.name}</button>
      </li>)}</ul>
      {category && stale && <div className="actions dish-conflicts">
        <button type="button" disabled={busy} onClick={() => void reload(category)}>Загрузить актуальную категорию</button>
      </div>}
      {category && needsChoice && <div className="actions dish-conflicts">
        <button type="button" onClick={() => { setName(category.name); setNeedsChoice(false); }}>Текущее: {category.name}</button>
        <button type="button" onClick={() => setNeedsChoice(false)}>Моё: {name}</button>
      </div>}
      <form className="stack narrow" onSubmit={submit}>
        <label>{category ? "Изменить категорию" : "Новая категория"}
          <input name="name" value={name} disabled={busy}
            onChange={event => { setName(event.target.value); setNeedsChoice(false); }} maxLength={80} required />
        </label>
        <div className="actions">
          <button className="admin-primary" disabled={busy || stale || needsChoice}>Сохранить категорию</button>
          {category && <>
            <button disabled={busy} type="button" onClick={() => leave(() => select())}>Новая категория</button>
            <button disabled={busy} type="button" className="admin-danger" onClick={() => setConfirmDelete(true)}>Удалить категорию</button>
          </>}
        </div>
      </form>
    </section>
    {discardDraft && <ConfirmDialog title="Сбросить черновик?" text="Несохранённые изменения в редакторе будут потеряны."
      cancel={() => setDiscardDraft(undefined)} confirm={() => { setDiscardDraft(undefined); discardDraft(); }} />}
    {confirmDelete && <ConfirmDialog title="Удалить категорию?" text="Категорию можно удалить после переноса всех её блюд."
      cancel={() => setConfirmDelete(false)} confirm={deleteCategory} />}
  </>;
}
