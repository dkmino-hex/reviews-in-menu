import { useEffect, useRef, useState, type FormEvent } from "react";
import { ReviewManagement } from "./Reviews";
import { json, message, type User } from "../api/client";

export function Auth({ register, onLogin }: { register: boolean; onLogin: (user: User) => void }) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState(false);
  const signingUp = register && !created;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const input = { login: form.get("login"), password: form.get("password") };
    setBusy(true);
    setError("");
    try {
      if (signingUp) {
        await json("/auth/register", "POST", { ...input, name: form.get("name") });
        setCreated(true);
      }
      onLogin(await json<User>("/auth/login", "POST", input));
      location.hash = "#/";
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  return <div className="account-page account-login">
    <h1>{signingUp ? "Регистрация" : "Вход"}</h1>
    {created && <p role="status">Аккаунт создан.</p>}
    <form className="paper-panel stack" onSubmit={submit}>
      {signingUp && <label>Имя<input name="name" maxLength={80} autoComplete="name" required /></label>}
      <label>Логин<input name="login" maxLength={64} autoComplete="username" required /></label>
      <label>Пароль<input name="password" type="password" minLength={signingUp ? 8 : undefined} autoComplete={signingUp ? "new-password" : "current-password"} required /></label>
      <button className="paper-button" disabled={busy}>{signingUp ? "Зарегистрироваться" : "Войти"}</button>
      {error && <p role="alert">{error}</p>}
    </form>
  </div>;
}

export function SessionDialog({ user, onLogin, onLeave }: { user: User; onLogin: (user: User) => void; onLeave: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const password = new FormData(event.currentTarget).get("password");
    setBusy(true);
    setError("");
    try {
      const next = await json<User>("/auth/login", "POST", { login: user.login, password });
      onLogin(next);
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  return <dialog ref={dialog} className="paper-dialog" aria-labelledby="expired-session-title" onCancel={event => event.preventDefault()}>
    <form className="dialog-content stack" onSubmit={submit}>
      <h2 id="expired-session-title">Сеанс завершён</h2>
      <p>Войдите снова как {user.name}, чтобы продолжить с открытой формы.</p>
      <input type="hidden" name="username" value={user.login} autoComplete="username" />
      <label>Пароль<input autoFocus type="password" name="password" autoComplete="current-password" required disabled={busy} /></label>
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <button type="submit" disabled={busy}>Войти снова</button>
        <button type="button" onClick={onLeave} disabled={busy}>Перейти ко входу</button>
      </div>
    </form>
  </dialog>;
}

export function Profile({ user, onUpdate }: { user: User; onUpdate: (user: User | null) => void }) {
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const name = String(data.get("name")).trim();
    const newPassword = String(data.get("newPassword"));
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await json("/me", "PATCH", { name, newPassword, currentPassword: data.get("currentPassword") });
      onUpdate({ ...user, name });
      if (newPassword) {
        form.reset();
        const field = form.elements.namedItem("name") as HTMLInputElement;
        field.value = name;
      }
      setNotice(newPassword ? "Пароль изменён. Другие сеансы завершены." : "Профиль сохранён");
    } catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }

  return <div className="account-page">
    <h1>Профиль</h1>
    <div className="account-spread">
      <form className="paper-panel stack" onSubmit={submit}>
        <h2>Личные данные</h2>
        <p className="account-login-label">Логин <strong>{user.login}</strong></p>
        <label>Имя<input name="name" defaultValue={user.name} maxLength={80} required /></label>
        <fieldset className="account-password stack">
          <legend>Смена пароля</legend>
          <label>Текущий пароль<input name="currentPassword" type="password" autoComplete="current-password" /></label>
          <label>Новый пароль<input name="newPassword" type="password" minLength={8} autoComplete="new-password" /></label>
        </fieldset>
        <button className="paper-button" disabled={busy}>Сохранить</button>
        {error && <p role="alert">{error}</p>}
        {notice && <p role="status">{notice}</p>}
      </form>
      {user.role === "visitor" && <div className="paper-panel"><ReviewManagement userID={user.id} /></div>}
    </div>
  </div>;
}
