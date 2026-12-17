import { useState, useEffect, useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { api, json, message, type Category, type Dish } from "../api/client";
import {
  Choice,
  choices,
  Controls,
  Directory,
  Index,
  labels,
  useManagement,
  useDetail,
  useLeaveWarning,
  type Entry,
  type Save,
} from "./Management";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { Pagination, usePagedList } from "./Pagination";

const units = { g: "г", ml: "мл", pcs: "шт." };
type Ingredient = Category & {
  category_id: number | null;
  unit: keyof typeof units;
  allergen_ids: number[];
  dishes?: string[];
};
export type Line = Pick<Ingredient, "name" | "unit" | "allergen_ids"> & {
  ingredient_id: number;
  ingredient_version: number;
  quantity: string;
  imported?: boolean;
};
type Recipe = Category & { visible: boolean; recipe: Line[] };
type Data = { categories: Entry[]; allergens: Entry[] };
const tabs = {
  dishes: "Состав блюд",
  ingredients: "Ингредиенты",
  categories: "Категории продуктов",
  allergens: "Аллергены",
};

export function recipeInput(lines: Line[]) {
  return lines.map(({ ingredient_id, ingredient_version, quantity }) => ({
    ingredient_id,
    ingredient_version,
    quantity: quantity.trim().replace(",", "."),
  }));
}
export function Recipes({ initialDish, changed, active }: { active: boolean; initialDish: number; changed: () => void }) {
  const { data, busy, save, feedback, clear, revision, recipeReset } = useManagement<Data>(
    "/admin/recipes",
    active,
    changed
  );
  const [tab, setTab] = useState<keyof typeof tabs>("dishes");
  const [dishID, selectDish] = useState(initialDish);
  const [ingredientID, selectIngredient] = useState(0);
  const [q, query] = useState("");
  const [term, search] = useState("");
  const dishes = usePagedList<Dish>("/admin/dishes", { q }, revision + Number(active));
  const products = usePagedList<Ingredient>("/admin/ingredients", { q: term }, revision + Number(active));
  const ingredient = useDetail<Ingredient>("/admin/ingredients/" + ingredientID, ingredientID, revision);
  useEffect(() => {
    if (!dishID && dishes.result?.items.length) selectDish(dishes.result.items[0].id);
  }, [dishID, dishes.result]);
  useEffect(() => {
    if (initialDish && leaveEntry()) {
      open(initialDish);
      setTab("dishes");
    }
  }, [initialDish]);
  const dish = useDetail<Recipe>("/admin/dishes/" + dishID + "/recipe", dishID, revision);
  const [dirty, setDirty] = useState(false);
  useEffect(() => setDirty(false), [recipeReset]);
  const [editingEntry, setEditingEntry] = useState(false);
  useLeaveWarning(editingEntry);
  function leaveEntry() {
    if (editingEntry && !window.confirm("Сбросить изменения в справочнике?")) return false;
    setEditingEntry(false);
    return true;
  }
  const [pending, setPending] = useState(0);
  useLeaveWarning(dirty);
  function open(id: number) {
    if (id === dishID) return;
    if (dirty) setPending(id);
    else {
      selectDish(id);
      clear();
    }
  }
  return (
    <fieldset className="management" disabled={busy} aria-label="Рецептуры">
      <div className="actions admin-menu-tabs" role="group" aria-label="Разделы рецептур">
        {Object.entries(tabs).map(([key, title]) => (
          <button
            type="button"
            key={key}
            aria-pressed={tab === key}
            onClick={() => {
              if (key !== tab && leaveEntry()) {
                setTab(key as keyof typeof tabs);
                clear();
                if (key === "ingredients") products.reload();
              }
            }}
          >
            {title}
          </button>
        ))}
      </div>
      {feedback}
      {data && (
        <>
          <div hidden={tab !== "dishes"}>
            {(dish.error || dishes.error) && <p role="alert">{dish.error || dishes.error}</p>}
            <Index
              title="Рецептуры"
              items={dishes.result?.items ?? []}
              selected={dishID}
              select={open}
              search={(v) => {
                query(v);
                dishes.setPage(1);
              }}
              detail={(d) => d.ingredients || "Без состава"}
              paging={<Pagination page={dishes.page} more={!!dishes.result?.has_more} change={dishes.setPage} />}
            >
              {dish.record ? (
                <RecipeForm key={dishID + "-" + recipeReset} dish={dish.record} save={save} dirty={setDirty} data={data} />
              ) : (
                <p>{dishID ? "Загружаем состав…" : "Добавьте первое блюдо в разделе «Меню»."}</p>
              )}
            </Index>
          </div>
          {tab === "ingredients" && (
            <Index
              title="Ингредиенты"
              items={products.result?.items ?? []}
              selected={ingredientID}
              select={(id) => {
                if (id !== ingredientID && leaveEntry()) {
                  selectIngredient(id);
                  clear();
                }
              }}
              add="Добавить"
              search={(v) => {
                search(v);
                products.setPage(1);
              }}
              paging={<Pagination page={products.page} more={!!products.result?.has_more} change={products.setPage} />}
              detail={(i) =>
                (data.categories.find((c) => c.id === i.category_id)?.name ?? "Без категории") + " · " + units[i.unit]
              }
            >
              {(ingredient.error || products.error) && <p role="alert">{ingredient.error || products.error}</p>}
              {(!ingredientID || ingredient.record) && (
                <IngredientForm
                  edit={() => setEditingEntry(true)}
                  key={ingredientID + "-" + ingredient.record?.version}
                  current={ingredient.record}
                  data={data}
                  save={save}
                  select={(id) => {
                    setEditingEntry(false);
                    selectIngredient(id);
                  }}
                />
              )}
            </Index>
          )}
          {(tab === "categories" || tab === "allergens") && (
            <Directory
              key={tab}
              dirty={editingEntry}
              setDirty={setEditingEntry}
              title={tabs[tab]}
              items={data[tab]}
              resource={tab === "allergens" ? "allergens" : "ingredient-categories"}
              save={save}
            />
          )}
        </>
      )}
      {!!pending && (
        <ConfirmDialog
          title="Сбросить черновик?"
          text="Изменения состава не сохранены."
          cancel={() => setPending(0)}
          confirm={() => {
            setDirty(false);
            selectDish(pending);
            setPending(0);
            clear();
          }}
        />
      )}
    </fieldset>
  );
}

function IngredientForm({
  current,
  data,
  save,
  select,
  edit,
}: {
  edit?: () => void;
  current?: Ingredient;
  data: Data;
  save: Save;
  select: (id: number) => void;
}) {
  const [category, setCategory] = useState(String(current?.category_id ?? ""));
  const [unit, setUnit] = useState<string>(current?.unit ?? "g");
  const dishes = current?.dishes ?? [];
  async function submit(values?: object) {
    const saved = await save("ingredients", current, values);
    if (saved !== undefined) select(saved);
  }
  return (
    <form
      className="stack"
      onChange={edit}
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        const fields = new FormData(e.currentTarget);
        void submit({
          name: fields.get("name"),
          category_id: Number(category),
          unit,
          allergen_ids: fields.getAll("allergen").map(Number),
        });
      }}
    >
      <h2>{current?.name ?? "Новый ингредиент"}</h2>
      <label>
        Название
        <input name="name" required maxLength={120} defaultValue={current?.name} />
      </label>
      <div className="admin-field-row">
        <Choice
          label="Категория продукта"
          placeholder="Без категории"
          value={category}
          change={(v) => {
            setCategory(v);
            edit?.();
          }}
          options={choices(data.categories)}
        />
        <Choice
          label="Единица измерения"
          value={unit}
          change={(v) => {
            setUnit(v);
            edit?.();
          }}
          options={labels(units)}
        />
      </div>
      <fieldset className="manage-checks">
        <legend>Заявленные аллергены</legend>
        {data.allergens.map((a) => (
          <label key={a.id}>
            <input type="checkbox" name="allergen" value={a.id} defaultChecked={current?.allergen_ids.includes(a.id)} />
            {a.name}
          </label>
        ))}
        {!data.allergens.length && <small>Заполните справочник «Аллергены».</small>}
      </fieldset>
      {dishes.length > 0 && (
        <p>
          <strong>В составе блюд</strong> {dishes.join(", ")}
        </p>
      )}
      <Controls current={current} saveLabel="Сохранить ингредиент" remove={() => void submit()} />
    </form>
  );
}

function NewProduct({ data, add, close }: { data: Data; add: (product: Ingredient) => void; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useLayoutEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  const create: Save = async (_, __, values) => {
    if (!values || busy) return;
    setBusy(true);
    setError("");
    try {
      const { id } = await json<{ id: number }>("/admin/ingredients", "POST", values);
      add({ ...(values as Ingredient), id, version: 1 });
      close();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
    return undefined;
  };
  return createPortal(
    <dialog
      className="paper-dialog management"
      ref={dialog}
      aria-label="Новый ингредиент"
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) close();
      }}
    >
      <fieldset className="dialog-content management stack" disabled={busy}>
        {error && <p role="alert">{error}</p>}
        <IngredientForm data={data} save={create} select={close} />
        <button type="button" onClick={close}>
          Отмена
        </button>
      </fieldset>
    </dialog>,
    document.body
  );
}

function asLine(i: Ingredient): Line {
  return {
    ingredient_id: i.id,
    ingredient_version: i.version,
    name: i.name,
    unit: i.unit,
    allergen_ids: i.allergen_ids,
    quantity: "",
  };
}

export function RecipeEditor({
  lines,
  change,
  disabled,
  options,
  revision = 0,
}: {
  lines: Line[];
  change: (v: Line[]) => void;
  disabled?: boolean;
  options?: Data;
  revision?: number;
}) {
  const [data, setData] = useState(options);
  const [error, setError] = useState("");
  const [creating, create] = useState(false);
  const [added, setAdded] = useState<number>();
  const [q, setQuery] = useState("");
  const [latest, setLatest] = useState<Map<number, Ingredient>>(new Map());
  const products = usePagedList<Ingredient>("/admin/ingredients", { q }, revision);
  useEffect(() => {
    if (options) {
      setData(options);
      products.reload();
      return;
    }
    const controller = new AbortController();
    api<Data>("/admin/recipes", { signal: controller.signal })
      .then(setData)
      .catch((e) => {
        if (!controller.signal.aborted) setError(message(e));
      });
    return () => controller.abort();
  }, [options, revision]);
  const available = (products.result?.items ?? []).filter((i) => !lines.some((l) => l.ingredient_id === i.id));
  const allergens = data?.allergens.filter((a) => lines.some((l) => l.allergen_ids.includes(a.id))) ?? [];
  function add(i: Ingredient) {
    setAdded(i.id);
    change([...lines, asLine(i)]);
    setQuery("");
    products.setPage(1);
    products.reload();
  }
  async function check() {
    setError("");
    try {
      const rows = await Promise.all(lines.map((l) => api<Ingredient>("/admin/ingredients/" + l.ingredient_id)));
      setLatest(new Map(rows.map((i) => [i.id, i])));
      if (rows.every((i, n) => i.version === lines[n].ingredient_version)) setError("Версии ингредиентов актуальны.");
    } catch (e) {
      setError(message(e) + " Уберите отсутствующий продукт из рецептуры.");
    }
  }
  return (
    <fieldset className="management stack" disabled={disabled}>
      <legend>Состав блюда</legend>
      {lines.map((l, n) => {
        const fresh = latest.get(l.ingredient_id);
        return (
          <div key={l.ingredient_id}>
            <div className="recipe-line">
              <strong>{l.name}</strong>
              <input
                autoFocus={l.ingredient_id === added}
                aria-label={"Количество · " + l.name}
                inputMode="decimal"
                maxLength={10}
                placeholder="Не задано"
                required={!l.imported}
                value={l.quantity}
                onChange={(e) => change(lines.map((v, k) => (n === k ? { ...v, quantity: e.target.value } : v)))}
              />
              <span>{units[l.unit]}</span>
              <button
                type="button"
                className="admin-danger"
                aria-label={"Убрать " + l.name}
                onClick={() => change(lines.filter((v) => v !== l))}
              >
                Убрать
              </button>
            </div>
            {fresh && fresh.version !== l.ingredient_version && (
              <p role="alert">
                Сейчас в справочнике — {fresh.name}, {units[fresh.unit]}.
                <button
                  type="button"
                  onClick={() =>
                    change(
                      lines.map((v) =>
                        v === l
                          ? { ...asLine(fresh), quantity: l.unit === fresh.unit ? l.quantity : "", imported: l.imported }
                          : v
                      )
                    )
                  }
                >
                  {l.unit === fresh.unit ? "Принять изменение" : "Обновить и ввести количество заново"}
                </button>
              </p>
            )}
          </div>
        );
      })}
      {!!lines.length && (
        <button type="button" onClick={check}>
          Проверить версии ингредиентов
        </button>
      )}
      <label>
        Найти продукт
        <input
          type="search"
          maxLength={120}
          value={q}
          placeholder="Поиск по справочнику"
          onKeyDown={(e) => {
            if (e.key === "Enter") e.preventDefault();
          }}
          onChange={(e) => {
            setQuery(e.target.value);
            products.setPage(1);
          }}
        />
      </label>
      {available.length > 0 && (
        <Choice
          label="Добавить ингредиент"
          value=""
          options={choices(available)}
          placeholder="Выберите из справочника"
          change={(v) => {
            const i = available.find((i) => String(i.id) === v);
            if (i) add(i);
          }}
        />
      )}
      <Pagination page={products.page} more={!!products.result?.has_more} change={products.setPage} />
      {(error || products.error) && <p role="status">{error || products.error}</p>}
      <button type="button" disabled={!data} onClick={() => create(true)}>
        + Создать ингредиент
      </button>
      {!!allergens.length && (
        <p>
          <strong>Заявленные аллергены</strong> {allergens.map((a) => a.name).join(", ")}
        </p>
      )}
      {creating && data && <NewProduct data={data} add={add} close={() => create(false)} />}
    </fieldset>
  );
}

function RecipeForm({ dish, save, dirty, data }: { dish: Recipe; save: Save; dirty: (v: boolean) => void; data: Data }) {
  const [base, setBase] = useState(dish);
  const [draft, setDraft] = useState<Line[]>();
  const [confirm, setConfirm] = useState(false);
  const lines = draft ?? dish.recipe.map((l) => ({ ...l, imported: !l.quantity }));
  function change(v?: Line[]) {
    if (!draft) setBase(dish);
    setDraft(v);
    dirty(!!v);
  }
  async function submit() {
    setConfirm(false);
    if ((await save("recipes", draft ? base : dish, { recipe: recipeInput(lines) })) !== undefined) change();
  }
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault();
        if (!lines.length && dish.recipe.length) setConfirm(true);
        else void submit();
      }}
    >
      <h2>{dish.name}</h2>
      <RecipeEditor lines={lines} change={change} options={data} />
      <div className="actions">
        <button className="admin-primary">Сохранить рецептуру</button>
        <button type="button" onClick={() => change()}>
          Сбросить изменения
        </button>
      </div>
      {confirm && (
        <ConfirmDialog
          title="Очистить рецептуру?"
          text="Блюдо останется в меню без состава."
          cancel={() => setConfirm(false)}
          confirm={() => void submit()}
        />
      )}
    </form>
  );
}
