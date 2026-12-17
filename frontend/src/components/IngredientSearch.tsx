import { useEffect, useId, useState, type KeyboardEvent } from "react";
import { Icon } from "./Icon";

const normalize = (value: string) => value.trim().toLocaleLowerCase("ru").replaceAll("ё", "е");

export type Option = { id: number; name: string };

export function IngredientSearch({ label, placeholder, options, selected, onChange }: {
  label: string;
  placeholder: string;
  options: Option[];
  selected: number[];
  onChange: (ids: number[]) => void;
}) {
  const id = useId();
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const term = normalize(query);
  const matches = term ? options.filter(option => normalize(option.name).includes(term)) : options;
  const activeId = open && matches[active] ? id + "-" + matches[active].id : undefined;
  const full = selected.length >= 20;

  useEffect(() => {
    if (activeId) document.getElementById(activeId)?.scrollIntoView({ block: "nearest" });
  }, [activeId]);

  function toggle(value: number) {
    if (selected.includes(value)) onChange(selected.filter(item => item !== value));
    else if (!full) onChange([...selected, value]);
    if (query) {
      setQuery("");
      setActive(-1);
    }
  }

  function close() {
    setOpen(false);
    setQuery("");
    setActive(-1);
  }

  function keyboard(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Escape" && open) {
      event.preventDefault();
      close();
      return;
    }
    if (event.key === "Enter" && open && matches[active]) {
      event.preventDefault();
      toggle(matches[active].id);
      return;
    }
    if (!matches.length || (event.key !== "ArrowDown" && event.key !== "ArrowUp")) return;
    event.preventDefault();
    setOpen(true);
    if (event.key === "ArrowDown") setActive(index => (index + 1) % matches.length);
    else setActive(index => index <= 0 ? matches.length - 1 : index - 1);
  }

  return <div className="ingredient-search">
    <label htmlFor={id}>{label}</label>
    <div className="select-field">
      <input id={id} type="search" role="combobox" aria-autocomplete="list" aria-expanded={open}
        aria-controls={open ? id + "-options" : undefined} aria-activedescendant={activeId}
        placeholder={selected.length && !open ? "Исключено · " + selected.length : placeholder} value={query} maxLength={120} autoComplete="off"
        onFocus={() => setOpen(true)} onClick={() => setOpen(true)} onBlur={close}
        onChange={event => { setQuery(event.target.value); setActive(event.target.value ? 0 : -1); setOpen(true); }}
        onKeyDown={keyboard} />
      <Icon name="chevron" />
      {open && <ul id={id + "-options"} className="select-options" role="listbox" aria-label={label}
        aria-multiselectable="true" onPointerDown={event => event.preventDefault()}>
        {matches.map((option, index) => {
          const checked = selected.includes(option.id);
          return <li key={option.id} id={id + "-" + option.id} role="option" aria-selected={checked}
            aria-disabled={full && !checked || undefined} className={index === active ? "is-active" : ""}
            onClick={() => toggle(option.id)}>
            <span className="select-option-label">{option.name}</span>
            {checked && <span className="select-option-mark" aria-hidden="true">✓</span>}
          </li>;
        })}
        {!matches.length && <li role="option" aria-disabled="true">Ничего не найдено</li>}
      </ul>}
    </div>
    {selected.length > 0 && <div className="actions ingredient-chips">
      {options.filter(option => selected.includes(option.id)).map(option =>
        <button type="button" key={option.id} aria-label={"Вернуть " + option.name}
          onClick={() => toggle(option.id)}>{option.name} ×</button>)}
    </div>}
    {full && <small role="status">Можно выбрать до 20 значений</small>}
  </div>;
}
