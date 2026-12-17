import { useEffect, useRef, useState } from "react";
import { api, json, message, type Category, type Dish, type Page, type User } from "../api/client";
import { DishReviews } from "./Reviews";
import { ReviewForm } from "./ReviewForm";
import { reviewDraftKey } from "./reviewDrafts";
import { Opinions } from "./Opinions";
import { IngredientSearch, type Option } from "../components/IngredientSearch";
import { Select } from "../components/Select";

import { rubles } from "../currency";

const dishesPerSpread = 2;
const spreadsPerPage = 20 / dishesPerSpread;
const ratings = new Intl.NumberFormat("ru-RU", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

function DishFeedback({ dish }: { dish: Dish }) {
  return <>
    <p className="menu-rating">
      <span aria-hidden="true">★</span>{" "}
      {dish.average_rating === null ? "Нет оценок" : <>
        <strong>{ratings.format(dish.average_rating)} из 5</strong>
        <span className="menu-rating-count"> · всего {dish.rating_count}</span>
      </>}
    </p>
    <Opinions summary={dish.opinions} />
  </>;
}

export function Menu({ selectedCategory = "" }: { selectedCategory?: string }) {
  const [categories, setCategories] = useState<Category[]>([]);
  const category = selectedCategory;
  const [query, setQuery] = useState("");
  const [ingredients, setIngredients] = useState<Option[]>([]);
  const [excluded, setExcluded] = useState<number[]>([]);
  const [allergens, setAllergens] = useState<Option[]>([]);
  const [avoid, setAvoid] = useState<number[]>([]);
  const [ingredientError, setIngredientError] = useState("");
  const [position, setPosition] = useState({ category, spread: 0 });
  const spread = position.category === category ? position.spread : 0;
  if (position.category !== category) setPosition({ category, spread: 0 });
  function setSpread(next: number) { setPosition({ category, spread: next }); }
  const [direction, setDirection] = useState("forward");
  const [result, setResult] = useState<Page<Dish>>();
  const [error, setError] = useState("");
  const catalog = useRef<HTMLElement>(null);
  const page = Math.floor(spread / spreadsPerPage) + 1;
  const offset = (spread % spreadsPerPage) * dishesPerSpread;
  const more = !!result && (offset + dishesPerSpread < result.items.length || result.has_more);

  useEffect(() => {
    const controller = new AbortController();
    api<Category[]>("/categories", { signal: controller.signal })
      .then(setCategories).catch(e => { if (!controller.signal.aborted) setError(message(e)); });
    api<Option[]>("/allergens", {signal:controller.signal}).then(setAllergens)
      .catch(e => { if (!controller.signal.aborted) setIngredientError(message(e)); });
    api<Option[]>("/ingredients", {signal:controller.signal}).then(setIngredients)
      .catch(e => { if (!controller.signal.aborted) setIngredientError(message(e)); });
    return () => controller.abort();
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    setResult(undefined);
    setError("");
    const timer = window.setTimeout(() => {
      const params = new URLSearchParams({ page: String(page), q: query, category });
      for (const allergen of avoid) params.append("exclude_allergen_id", String(allergen));
      for (const ingredient of excluded) params.append("exclude_ingredient_id", String(ingredient));
      api<Page<Dish>>("/dishes?" + params, { signal: controller.signal }).then(setResult)
        .catch(e => { if (!controller.signal.aborted) setError(message(e)); });
    }, 150);
    return () => { clearTimeout(timer); controller.abort(); };
  }, [category, query, page, excluded, avoid]);

  function openBook() {
    catalog.current?.focus({ preventScroll: true });
    catalog.current?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
  }

  function turnBook(step: -1 | 1) {
    if (step === -1 ? !spread : !more) return;
    setDirection(step === 1 ? "forward" : "back");
    setSpread(spread + step);
  }

  return <div className="menu-book">
    <div className="book-hero">
      <div className="book-intro">
        <h1>меню</h1>
        <p>Блюда и впечатления гостей</p>
        <button className="paper-button" onClick={openBook}>Открыть меню <span aria-hidden="true">↘</span></button>
      </div>
      <div className="book-object" aria-hidden="true">
        <div className="book-page-edge"></div>
        <div className="book-cover">
          <div className="book-label"><b>Меню</b></div>
          <span className="book-sticker">✷</span>
        </div>
        <span className="book-bookmark"></span>
      </div>
    </div>
    <section className="book-catalog" ref={catalog} tabIndex={-1} aria-label="Блюда меню">
      <div className="filters menu-filters">
        <label>Название блюда<input type="search" placeholder="Найти блюдо" maxLength={120} value={query} onChange={e => { setQuery(e.target.value); setSpread(0); }} /></label>
        <div className="field-label">Категория<Select label="Категория меню" value={category} onChange={value => { location.hash = value ? `#/?category=${value}` : "#/"; }}
          options={[{ value: "", label: "Все категории" }, ...categories.map(c => ({ value: String(c.id), label: c.name }))]} /></div>
        {ingredients.length > 0 && <IngredientSearch label="Исключить ингредиенты" placeholder="Например, оливки"
          options={ingredients} selected={excluded} onChange={ids => { setExcluded(ids); setSpread(0); }} />}
        {allergens.length > 0 && <IngredientSearch label="Исключить заявленные аллергены" placeholder="Найти аллерген"
          options={allergens} selected={avoid} onChange={ids => { setAvoid(ids); setSpread(0); }} />}
        {allergens.length > 0 && <small>Фильтр учитывает только отмеченные рестораном аллергены. Уточните состав у персонала.</small>}
        {ingredientError && <p role="alert">{ingredientError}</p>}
      </div>
      <div className="menu-paper" aria-busy={!result && !error}>
        {error ? <p className="menu-status" role="alert">{error}</p> : !result ? <p className="menu-status" role="status">Загружаем меню…</p> :
          result.items.length === 0 ? <p className="menu-status">Блюда не найдены.</p> :
          <ul className={`menu-spread turn-${direction}`} key={spread}>
            {result.items.slice(offset, offset + dishesPerSpread).map(d => <li className="menu-leaf" key={d.id}>
              <p className="menu-category"><a href={`#/?category=${d.category_id}`}>{categories.find(c => c.id === d.category_id)?.name}</a></p>
              <h2><a href={`#/dishes/${d.id}`}>{d.name}</a></h2>
              <a className="menu-photo" href={`#/dishes/${d.id}`} aria-label={`Открыть блюдо: ${d.name}`}>
                {d.photo ? <img src={d.photo} alt={d.name} loading="lazy" /> : <span>Фото скоро появится</span>}
              </a>
              <div>
                <p className="menu-price">{rubles.format(Number(d.price))}</p>
                <DishFeedback dish={d} />
              </div>
            </li>)}
          </ul>}
        {(spread > 0 || more) && <div className="menu-pages" role="group" aria-label="Перелистывание меню">
          <button disabled={spread === 0} onClick={() => turnBook(-1)}><span aria-hidden="true">← </span>Назад</button>
          <span aria-live="polite">Разворот {spread + 1}</span>
          <button disabled={!more} onClick={() => turnBook(1)}>Дальше<span aria-hidden="true"> →</span></button>
        </div>}
      </div>
    </section>
  </div>;
}

const ownReviewMessages = {
  removed: "Повторная публикация отзыва на это блюдо закрыта модератором.",
  pending: "Ваш отзыв ожидает проверки.",
  hidden: "Ваш отзыв скрыт. Причину можно посмотреть в профиле.",
  published: "Ваш отзыв опубликован. Изменить его можно в профиле.",
};

export function DishPage({ id, user }: { id: string; user: User | null | undefined }) {
  const [dish, setDish] = useState<Dish>();
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    api<Dish>("/dishes/" + encodeURIComponent(id), { signal: controller.signal }).then(setDish)
      .catch(e => { if (!controller.signal.aborted) setError(message(e)); });
    return () => controller.abort();
  }, [id, revision]);

  return <>
    <a href="#/" className="nav-pill">К меню</a>
    {error && <p role="alert">{error}</p>}
    {!error && !dish && <p role="status">Загружаем блюдо…</p>}
    {!error && dish && <>
      <h1>{dish.name}</h1>
      {dish.photo && <img className="dish-photo" src={dish.photo} alt={dish.name} />}
      <p>{dish.description}</p>
      {dish.ingredients && <p><strong>Состав</strong> {dish.ingredients}</p>}
      {dish.allergens.length>0 && <p><strong>Заявленные аллергены</strong> {dish.allergens.join(", ")}</p>}
      <p>{dish.price} ₽ {dish.portion && ` · ${dish.portion} ${dish.unit === "g" ? "г" : "мл"}`}</p>
      <DishFeedback dish={dish} />
      {user?.role === "visitor" && <section>
        {dish.my_review_state
          ? <p>{ownReviewMessages[dish.my_review_state]}</p>
          : <ReviewForm draftKey={reviewDraftKey(user.id, "new", dish.id)}
            submit={input => json("/dishes/" + dish.id + "/reviews", "POST", input)}
            saved={() => {
              setDish({ ...dish, my_review_state: "pending" });
              setRevision(n => n + 1);
            }} />}
        <p><a href="#/profile">Мои отзывы</a></p>
      </section>}
      {user === null && <p><a href="#/login">Войдите, чтобы оставить отзыв</a></p>}
      <DishReviews key={`${revision}-${user?.id ?? "guest"}`} dishID={dish.id} user={user} />
    </>}
  </>;
}
