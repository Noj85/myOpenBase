import { useEffect, useMemo, useRef, useState } from "react"
import { NavLink, Outlet, useLocation, useNavigate, useParams } from "react-router-dom"
import { useQuery } from "@tanstack/react-query"
import { api, type Project } from "../api"
import { envLabel } from "../text"
import { Button, Glyph, Icon, Mark, Status, Tag, ToastProvider } from "./ui"

const sections = [
  ["", "Overview", "overview"],
  ["connect", "Connect", "connect"],
  ["sql", "SQL", "sql"],
  ["migrations", "Migrations", "migrations"],
  ["backups", "Backups", "backups"],
  ["logs", "Logs", "logs"],
  ["settings", "Settings", "settings"],
] as const

export function visualStatus(project: Project): "running" | "stopped" | "problem" | "starting" {
  if (project.problem || project.status === "failed") return "problem"
  if (project.status === "starting") return "starting"
  if (project.status === "stopped") return "stopped"
  return "running"
}

export function Shell() {
  return (
    <ToastProvider>
      <Frame />
    </ToastProvider>
  )
}

function Frame() {
  const { slug = "" } = useParams()
  const location = useLocation()
  const navigate = useNavigate()
  const projects = useQuery({ queryKey: ["projects"], queryFn: () => api<Project[]>("/api/projects"), refetchInterval: 5000 })
  const current = projects.data?.find((project) => project.slug === slug) || (!slug ? projects.data?.[0] : undefined)
  const focusSlug = slug || current?.slug || ""
  const [finder, setFinder] = useState(false)
  const [menu, setMenu] = useState(false)
  const dark = useThemeDark()

  useEffect(() => {
    document.body.classList.remove("menu-open")
    setMenu(false)
    const title = document.querySelector("h1")
    if (title instanceof HTMLElement) title.focus({ preventScroll: true })
  }, [location.pathname])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault()
        setFinder(true)
      }
      if (event.key === "Escape") setMenu(false)
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  useEffect(() => {
    document.body.classList.toggle("menu-open", menu)
  }, [menu])

  return (
    <>
      <a className="skip" href="#main">Skip to content</a>
      <div className="shell">
        <aside className="side" id="side">
          <NavLink className="brand" to="/" onClick={() => setMenu(false)}><Mark /><span>myOpenBase</span></NavLink>
          {current && (
            <div className="stack" style={{ gap: 12 }}>
              <button className="switcher" type="button" onClick={() => setFinder(true)} aria-label={`${current.name}, ${visualStatus(current)}. Switch project`}>
                <Glyph color={current.color || "ochre"} on={visualStatus(current) !== "stopped"} />
                <span><b>{current.name}</b><Status status={visualStatus(current)} /></span>
                <Icon name="down" />
              </button>
              <nav className="nav" aria-label={current.name}>
                {sections.map(([path, label, icon]) => {
                  const to = path ? `/p/${focusSlug}/${path}` : `/p/${focusSlug}`
                  return (
                    <NavLink key={label} to={to} end={path === ""} onClick={() => setMenu(false)}>
                      <Icon name={icon} />{label}
                      {icon === "migrations" && current.pendingMigrations > 0 && <Tag kind="wait">{current.pendingMigrations} pending</Tag>}
                    </NavLink>
                  )
                })}
              </nav>
            </div>
          )}
          <nav className={current ? "nav side-end" : "nav"} aria-label="Panel">
            <NavLink to="/" end onClick={() => setMenu(false)}><Icon name="projects" />All projects</NavLink>
            <NavLink to="/server" onClick={() => setMenu(false)}><Icon name="settings" />Server</NavLink>
            <NavLink to="/audit" onClick={() => setMenu(false)}><Icon name="audit" />Audit log</NavLink>
            <NavLink to="/account" onClick={() => setMenu(false)}><Icon name="account" />Account</NavLink>
            <button type="button" onClick={toggleTheme}><Icon name={dark ? "sun" : "moon"} />{dark ? "Light theme" : "Dark theme"}</button>
          </nav>
        </aside>
        <button className="scrim" type="button" aria-label="Close menu" tabIndex={-1} onClick={() => setMenu(false)} />
        <main className="main" id="main">
          <div className="page">
            <div className="topbar">
              <Button kind="icon" className="mobile-only" aria-label="Menu" onClick={() => setMenu(true)} icon="menu" />
              {slug && current && <span className="row mobile-only"><Glyph color={current.color || "ochre"} on={visualStatus(current) !== "stopped"} /><Status status={visualStatus(current)} /></span>}
              {slug && current && <span className="row"><span className="strong">{current.name}</span><Tag>{envLabel(current.environment)}</Tag></span>}
              <Button className="push" onClick={() => setFinder(true)} icon="search">
                <span className="desktop-only">Find</span>
                <span className="kbd desktop-only">⌘K</span>
                <span className="sr">Find a project or page</span>
              </Button>
              {slug && current && (
                <a className="btn" href={current.dashboardUrl} target="_blank" rel="noreferrer">
                  <Icon name="external" /><span className="desktop-only">Open PocketBase admin</span><span className="sr">Open PocketBase admin in a new tab</span>
                </a>
              )}
            </div>
            <Outlet />
          </div>
        </main>
      </div>
      {finder && <Finder slug={focusSlug} projects={projects.data || []} onClose={() => setFinder(false)} onOpen={(to) => { setFinder(false); navigate(to) }} />}
    </>
  )
}

function useThemeDark() {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark" || (!document.documentElement.dataset.theme && matchMedia("(prefers-color-scheme: dark)").matches))
  useEffect(() => {
    const obs = new MutationObserver(() => {
      const theme = document.documentElement.dataset.theme
      setDark(theme === "dark" || (!theme && matchMedia("(prefers-color-scheme: dark)").matches))
    })
    obs.observe(document.documentElement, { attributes: true })
    return () => obs.disconnect()
  }, [])
  return dark
}

function toggleTheme() {
  const theme = document.documentElement.dataset.theme
  const dark = theme === "dark" || (!theme && matchMedia("(prefers-color-scheme: dark)").matches)
  const next = dark ? "light" : "dark"
  document.documentElement.dataset.theme = next
  localStorage.setItem("myopenbase-theme", next)
}

function Finder({ slug, projects, onClose, onOpen }: { slug: string; projects: Project[]; onClose: () => void; onOpen: (to: string) => void }) {
  const [query, setQuery] = useState("")
  const [cursor, setCursor] = useState(0)
  const items = useMemo(() => {
    const rows = [
      ...projects.map((project) => ({ title: project.name, hint: visualStatus(project) === "problem" ? "Needs attention" : visualStatus(project) === "stopped" ? "Stopped" : visualStatus(project) === "starting" ? "Starting" : "Running", to: `/p/${project.slug}`, icon: "", color: project.color, on: visualStatus(project) !== "stopped" })),
      ...(slug ? sections.map(([path, label]) => ({ title: label, hint: `in ${slug}`, to: path ? `/p/${slug}/${path}` : `/p/${slug}`, icon: path || "overview", color: "", on: true })) : []),
      { title: "All projects", hint: "", to: "/", icon: "projects", color: "", on: true },
      { title: "Server", hint: "", to: "/server", icon: "settings", color: "", on: true },
      { title: "Audit log", hint: "", to: "/audit", icon: "audit", color: "", on: true },
      { title: "Account", hint: "", to: "/account", icon: "account", color: "", on: true },
    ]
    return rows.filter((row) => `${row.title} ${row.hint}`.toLowerCase().includes(query.toLowerCase()))
  }, [projects, query, slug])
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    return () => { if (dialog?.open) dialog.close() }
  }, [])
  return (
    <dialog ref={ref} className="finder" aria-label="Find a project or page" onClose={onClose} onCancel={(event) => { event.preventDefault(); onClose() }}>
      <div className="dialog">
        <div className="row" style={{ flexWrap: "nowrap" }}>
          <div className="searchbox">
            <Icon name="search" />
            <label className="sr" htmlFor="fq">Find</label>
            <input id="fq" className="input" placeholder="Find a project or page" autoComplete="off" autoFocus value={query} onChange={(event) => { setQuery(event.target.value); setCursor(0) }} onKeyDown={(event) => {
              if (event.key === "ArrowDown") { event.preventDefault(); setCursor((n) => Math.min(n + 1, items.length - 1)) }
              if (event.key === "ArrowUp") { event.preventDefault(); setCursor((n) => Math.max(n - 1, 0)) }
              if (event.key === "Enter" && items[cursor]) onOpen(items[cursor].to)
            }} />
          </div>
          <Button kind="icon" aria-label="Close" icon="close" onClick={onClose} />
        </div>
        <nav className="nav" style={{ maxHeight: "50vh", overflow: "auto", padding: 4 }}>
          {items.length === 0 && <p className="soft" style={{ padding: 12 }}>Nothing with that name.</p>}
          {items.map((item, index) => (
            <a key={item.to + item.title} href={item.to} aria-current={index === cursor ? "true" : undefined} onClick={(event) => { event.preventDefault(); onOpen(item.to) }}>
              {item.color ? <Glyph color={item.color} on={item.on} /> : <Icon name={item.icon} />}
              {item.title}<span className="small soft" style={{ marginLeft: "auto" }}>{item.hint}</span>
            </a>
          ))}
        </nav>
      </div>
    </dialog>
  )
}
