import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { Icon } from "./Icon";

type Option = { value: string; label: string; disabled?: boolean };

export function Select({ label, options, value, defaultValue = "", onChange, name, required = false, disabled = false }: {
  label: string; options: Option[]; value?: string; defaultValue?: string;
  onChange?: (value: string) => void; name?: string; required?: boolean; disabled?: boolean;
}) {
  const [internal, setInternal] = useState(defaultValue);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const [invalid, setInvalid] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const search = useRef({ text: "", time: 0 });
  const id = useId();
  const selected = value ?? internal;

  useEffect(() => {
    if (!open) return;
    const dismiss = (event: PointerEvent) => { if (!root.current?.contains(event.target as Node)) setOpen(false); };
    document.addEventListener("pointerdown", dismiss);
    return () => document.removeEventListener("pointerdown", dismiss);
  }, [open]);

  useEffect(() => {
    if (open) document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: "nearest" });
  }, [open, active, id]);

  function choose(index: number) {
    const option = options[index];
    if (!option || option.disabled) return;
    setInternal(option.value);
    onChange?.(option.value);
    setInvalid(false);
    setOpen(false);
    trigger.current?.focus();
  }

  function openAt(index: number) {
    setActive(index);
    setOpen(true);
  }

  function keyboard(event: KeyboardEvent<HTMLButtonElement>) {
    const enabled = options.map((option, index) => option.disabled ? -1 : index).filter(index => index >= 0);
    if (!enabled.length) return;

    switch (event.key) {
      case "Home":
      case "End":
        event.preventDefault();
        openAt(event.key === "Home" ? enabled[0] : enabled[enabled.length - 1]);
        return;
      case "ArrowDown":
      case "ArrowUp": {
        event.preventDefault();
        const current = enabled.indexOf(open ? active : options.findIndex(option => option.value === selected));
        const step = event.key === "ArrowUp" ? -1 : 1;
        const next = Math.max(0, Math.min(enabled.length - 1, current + step));
        openAt(enabled[next]);
        return;
      }
      case "Enter":
      case " ":
        event.preventDefault();
        if (open) choose(active);
        else openAt(Math.max(0, options.findIndex(option => option.value === selected && !option.disabled)));
        return;
      case "Escape":
        event.preventDefault();
        setOpen(false);
        return;
      case "Tab":
        setOpen(false);
        return;
    }

    if (event.key.length !== 1 || event.ctrlKey || event.metaKey || event.altKey) return;
    event.preventDefault();
    const now = Date.now();
    const prefix = now - search.current.time < 600 ? search.current.text : "";
    search.current = { text: prefix + event.key.toLocaleLowerCase("ru"), time: now };
    const found = enabled.find(index => options[index].label.toLocaleLowerCase("ru").startsWith(search.current.text));
    if (found !== undefined) openAt(found);
  }

  return <div className="select-field" ref={root}>
    <select className="select-native" name={name} value={selected} required={required} disabled={disabled} tabIndex={-1} aria-hidden="true"
      onChange={e => { setInternal(e.target.value); onChange?.(e.target.value); }}
      onInvalid={e => { e.preventDefault(); setInvalid(true); trigger.current?.focus(); }}>
      {options.map(option => <option key={option.value} value={option.value} disabled={option.disabled}>{option.label}</option>)}
    </select>
    <button type="button" className="select-trigger" ref={trigger} role="combobox" aria-label={label}
      aria-expanded={open} aria-controls={id} aria-haspopup="listbox" aria-required={required || undefined}
      aria-invalid={invalid || undefined} aria-describedby={invalid ? `${id}-error` : undefined}
      aria-activedescendant={open ? `${id}-${active}` : undefined} disabled={disabled} onKeyDown={keyboard}
      onClick={() => { setActive(Math.max(0, options.findIndex(o => o.value === selected && !o.disabled))); setOpen(!open); }}>
      <span>{options.find(o => o.value === selected)?.label ?? "Выберите значение"}</span><Icon name="chevron" />
    </button>
    {open && <ul id={id} className="select-options" role="listbox" aria-label={label}>
      {options.map((option, index) => <li key={option.value} id={`${id}-${index}`} role="option"
        aria-selected={selected === option.value} aria-disabled={option.disabled || undefined}
        className={index === active ? "is-active" : ""} onPointerMove={() => { if (!option.disabled) setActive(index); }}
        onPointerDown={e => e.preventDefault()} onClick={() => choose(index)}><span className="select-option-label">{option.label}</span>{selected === option.value && <span className="select-option-mark" aria-hidden="true">✓</span>}</li>)}
    </ul>}
    {invalid && <small id={`${id}-error`} role="alert">Выберите значение</small>}
  </div>;
}
