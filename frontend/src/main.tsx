import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { api, APIError, message, type User } from "./api/client";
import { Auth, Profile, SessionDialog } from "./pages/Account";
import { Admin } from "./pages/Admin";
import { DishPage, Menu } from "./pages/Menu";
import { ConfirmDialog } from "./components/ConfirmDialog";
import { Icon } from "./components/Icon";
import "@fontsource-variable/cormorant-garamond";
import "@fontsource-variable/geist";
import "./style.css";
import "./branding.css";
import "./design-system.css";
import "./pages/management.css";

function hasDrafts() {
  return !window.dispatchEvent(new Event("reviews-check-drafts", { cancelable: true }));
}

function App() {
  const [route, setRoute] = useState(location.hash.slice(1));
  const [user, setUser] = useState<User | null | undefined>();
  const [expired, setExpired] = useState(false);
  const lastUser = useRef<User | null>(null);
  const [error, setError] = useState("");
  const sessionRequest = useRef<AbortController | null>(null);
  const channel = useRef<BroadcastChannel | null>(null);

  const [leaving, setLeaving] = useState<"navigate" | "logout">();
  useEffect(() => {
    function update() {
      const next = location.hash.slice(1);
      if (next !== route && lastUser.current && hasDrafts()) setLeaving("navigate");
      else {
        setLeaving(undefined);
        setRoute(next);
      }
    }
    window.addEventListener("hashchange", update);
    return () => window.removeEventListener("hashchange", update);
  }, [route]);

  useEffect(() => {
    function checkSession() {
      sessionRequest.current?.abort();
      const controller = new AbortController();
      sessionRequest.current = controller;
      api<User>("/me", { signal: controller.signal }).then(next => {
        if (controller.signal.aborted) return;
        lastUser.current = next;
        setUser(next);
        setError("");
        setExpired(false);
      }).catch(e => {
        if (controller.signal.aborted) return;
        if (e instanceof APIError && e.status === 401) {
          if (lastUser.current) setExpired(true);
          else setUser(null);
          return;
        }
        setError(message(e));
        if (!lastUser.current) setUser(null);
      });
    }
    checkSession();
    if (typeof BroadcastChannel !== "undefined") {
      channel.current = new BroadcastChannel("reviews-session");
      channel.current.onmessage = checkSession;
    }
    window.addEventListener("reviews-session-check", checkSession);
    return () => {
      window.removeEventListener("reviews-session-check", checkSession);
      sessionRequest.current?.abort();
      channel.current?.close();
    };
  }, []);

  function updateUser(next: User | null) {
    sessionRequest.current?.abort();
    lastUser.current = next;
    setUser(next);
    setExpired(false);
    setError("");
    channel.current?.postMessage("refresh");
  }

  async function logout() {
    setError("");
    try { await api("/auth/logout", { method: "POST" }); updateUser(null); location.hash = "#/"; }
    catch (e) { setError(message(e)); }
  }

  const id = /^\/dishes\/([^/]+)$/.exec(route)?.[1];
  const [routePath, routeQuery] = route.split("?", 2);
  const params = new URLSearchParams(routeQuery);
  const category = params.get("category") ?? "";
  const editorDish = params.get("dish") ?? "";
  const login = route === "/login";
  const register = route === "/register";
  const profile = route === "/profile";
  const admin = routePath === "/admin";
  const menu = !id && !["/profile", "/admin", "/login", "/register"].includes(routePath);

  function renderPage() {
    if (login || register) return <Auth key={route} register={register} onLogin={updateUser} />;
    if (id) return <DishPage key={id + "-" + (user?.id ?? "guest")} id={id} user={user} />;
    if (!profile && !admin) return <Menu selectedCategory={category} />;
    if (user === undefined) return <p role="status">Проверяем сеанс…</p>;
    if (!user) return <p><a href="#/login">Войдите в аккаунт</a></p>;
    if (profile) return <Profile key={user.id} user={user} onUpdate={updateUser} />;
    if (user.role !== "admin") return <p>Доступно администратору.</p>;
    return <Admin key={user.id + ":" + editorDish} adminID={user.id} editorDish={editorDish} />;
  }

  return <>
    <header className="site-header"><nav aria-label="Основная навигация">
      <a href="#/" className="brand" aria-label="Разбивака — меню ресторана">Разбивака</a>
      <div className="header-actions">
        <a href="#/" className="nav-pill" aria-current={menu ? "page" : undefined}><Icon name="book" />Меню</a>
        {user && <>
          <a href="#/profile" className="nav-pill" aria-current={profile ? "page" : undefined}><Icon name="user" />Профиль</a>
          {user.role === "admin" &&
            <a href="#/admin" className="nav-pill" aria-current={admin ? "page" : undefined}><Icon name="settings" />Кабинет</a>}
          <button className="nav-pill" onClick={() => hasDrafts() ? setLeaving("logout") : void logout()}><Icon name="logout" />Выйти</button>
        </>}
        {user === undefined && <span className="nav-pill" role="status">Проверяем сеанс…</span>}
        {user === null && <>
          <a href="#/login" className="nav-pill" aria-current={login ? "page" : undefined}>Войти</a>
          <a href="#/register" className="nav-pill nav-primary" aria-current={register ? "page" : undefined}>
            Регистрация<Icon name="arrow" />
          </a>
        </>}
      </div>
    </nav></header>
    <main>
      {error && <p role="alert">{error}</p>}
      {renderPage()}
    </main>
    {leaving && <ConfirmDialog title="Сбросить черновики?" text="Несохранённые изменения в кабинете будут потеряны."
      cancel={() => {
        if (leaving === "navigate") history.replaceState(history.state, "", "#" + route);
        setLeaving(undefined);
      }}
      confirm={() => {
        setLeaving(undefined);
        if (leaving === "logout") void logout();
        else setRoute(location.hash.slice(1));
      }} />}
    {expired && user && <SessionDialog key={user.id} user={user} onLogin={updateUser} onLeave={() => { updateUser(null); location.hash = "#/login"; }} />}
  </>;
}

createRoot(document.getElementById("root")!).render(<App />);
