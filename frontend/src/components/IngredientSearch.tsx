import { useId, useState, type KeyboardEvent } from "react";

const normalize = (value: string) => value.trim().toLocaleLowerCase("ru").replaceAll("ё", "е");

export function IngredientSearch({ options, onSelect }: {
  options: string[];
  onSelect: (ingredient: string) => void;
}) {
  const id = useId();
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const term = normalize(query);
  const matches = term ? options.filter(option => normalize(option).includes(term)).slice(0, 8) : [];
  const expanded = open && matches.length > 0;
  const optionId = (index: number) => id + "-" + index;

  function choose(ingredient: string) {
    onSelect(ingredient);
    setQuery("");
    setActive(-1);
    setOpen(false);
  }

  function keyboard(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Escape" && open) {
      event.preventDefault();
      setOpen(false);
      return;
    }
    if (event.key === "Enter" && expanded && matches[active]) {
      event.preventDefault();
      choose(matches[active]);
      return;
    }
    if (!matches.length || (event.key !== "ArrowDown" && event.key !== "ArrowUp")) return;
    event.preventDefault();
    setOpen(true);
    if (event.key === "ArrowDown") {
      setActive(index => Math.min(index + 1, matches.length - 1));
      return;
    }
    setActive(index => index <= 0 ? matches.length - 1 : index - 1);
  }

  return <div className="ingredient-search select-field">
    <label htmlFor={id}>Исключить ингредиенты</label>
    <input id={id} type="search" role="combobox" aria-autocomplete="list" aria-expanded={expanded}
      aria-controls={expanded ? id + "-options" : undefined}
      aria-activedescendant={expanded && active >= 0 ? optionId(active) : undefined}
      placeholder="Например, оливки" value={query} maxLength={120} autoComplete="off"
      onFocus={() => setOpen(true)} onBlur={() => setOpen(false)}
      onChange={event => { setQuery(event.target.value); setActive(-1); setOpen(true); }}
      onKeyDown={keyboard} />
    {expanded && <ul id={id + "-options"} className="select-options" role="listbox" aria-label="Подходящие ингредиенты">
      {matches.map((option, index) => <li key={option} id={optionId(index)} role="option" aria-selected={index === active}
        onPointerMove={() => setActive(index)} onPointerDown={event => event.preventDefault()} onClick={() => choose(option)}>{option}</li>)}
    </ul>}
    <div className="select-options ingredient-empty" role="status">
      {open && term && matches.length === 0 ? "Ингредиенты не найдены" : ""}
    </div>
  </div>;
}
