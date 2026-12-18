import { useEffect, useState, type ReactNode } from "react"
import { Link, useNavigate, useParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, formatBytes, formatUptime, type Project } from "../api"
import { activitySentence, envLabel, parseLog, saidTime } from "../text"
import { visualStatus } from "../components/Shell"
import { Button, COLORS, copyText, Dialog, ErrorNote, Field, Glyph, Icon, Note, Panel, Skeleton, Switch, TimeText, useShowSkeleton, useToast } from "../components/ui"
import { NewProject } from "./Home"

export function useProject() {
  const { slug = "" } = useParams()
  return useQuery({ queryKey: ["project", slug], queryFn: () => api<Project>(`/api/projects/${slug}`), refetchInterval: 4000 })
}

export function OverviewPage() {
  const { slug = "" } = useParams()
  const project = useProject()
  const audit = useQuery({ queryKey: ["audit", slug], queryFn: () => api<{ id: number; at: string; action: string; projectSlug: string; detail: string }[]>(`/api/audit?project=${slug}`) })
  const qc = useQueryClient()
  const toast = useToast()
  const [stop, setStop] = useState(false)
  const skeleton = useShowSkeleton(project.isLoading)
  const act = useMutation({
    mutationFn: (action: "start" | "stop" | "restart") => api(`/api/projects/${slug}/${action}`, { method: "POST", body: "{}" }),
    onSuccess: async (_data, action) => {
      const word = action === "stop" ? "is stopped" : action === "restart" ? "restarted" : "is running"
      toast(`${project.data?.name || slug} ${word}`)
      await qc.invalidateQueries({ queryKey: ["project", slug] })
    },
  })
  const p = project.data
  if (skeleton) return <Skeleton />
  if (!p && project.isLoading) return null
  if (!p) return <ErrorNote error={project.error} />
  const status = visualStatus(p)
  const on = status === "running"
  const starting = status === "starting"
  const bad = status === "problem"
  const next = ([
    !p.lastBackupAt ? { icon: "upload", title: "Bring in data from an existing PocketBase", detail: "Upload a backup zip on the same PocketBase version, or a newer one.", to: `/p/${slug}/backups?upload=1` } : null,
    p.pendingMigrations > 0 ? { icon: "migrations", title: `Apply ${p.pendingMigrations} pending migration${p.pendingMigrations === 1 ? "" : "s"}`, detail: "These files have not touched the database yet", to: `/p/${slug}/migrations` } : null,
    p.backupOverdue || !p.lastBackupAt ? { icon: "backups", title: p.lastBackupAt ? "A backup is overdue" : "Turn on automatic backups", detail: p.lastBackupAt ? <>Last backup <TimeText iso={p.lastBackupAt} /></> : "Nothing is being saved for this project yet", to: `/p/${slug}/backups` } : null,
  ] satisfies Array<{ icon: string; title: string; detail: ReactNode; to: string } | null>).filter((item) => item !== null)
  const label = act.isPending ? (act.variables === "stop" ? "Stopping" : "Starting") : ""
  return (
    <div className="stack-lg">
      <h1 className="sr" tabIndex={-1}>Overview</h1>
      {project.isError && <Note kind="danger" icon="warning"><p className="strong">The panel cannot be reached.</p><p>Showing this project from <TimeText iso={new Date(project.dataUpdatedAt).toISOString()} />.</p></Note>}
      <ErrorNote error={act.error} />
      <section className="hero" data-status={status} style={{ ["--pocket" as string]: `var(--pocket-${p.color || "ochre"})` }}>
        <span className="pocket-tab" />
        <div className="hero-front">
          <div className="row row-wide between">
            <h2 className="hero-line"><span className={`status-${status}`}><Icon name={`status-${status}`} /></span>{p.name} {on ? "is running" : starting ? "is starting" : bad ? "needs attention" : "is stopped"}</h2>
            <div className="row">
              {on && <Button icon="restart" disabled={act.isPending} onClick={() => act.mutate("restart")}>{label || "Restart"}</Button>}
              {on && <Button icon="stop" disabled={act.isPending} onClick={() => setStop(true)}>{act.variables === "stop" && act.isPending ? "Stopping" : "Stop"}</Button>}
              {bad && <Link className="btn" to={`/p/${slug}/logs`}><Icon name="logs" />See logs</Link>}
              {bad && <Button kind="primary" icon="restart" disabled={act.isPending} onClick={() => act.mutate("restart")}>{act.isPending ? "Starting" : "Restart"}</Button>}
              {!on && !bad && <Button kind="primary" icon="play" disabled={act.isPending || starting} onClick={() => act.mutate("start")}>{act.isPending || starting ? "Starting" : "Start"}</Button>}
            </div>
          </div>
          {!on && !starting && <Note kind={bad ? "danger" : "caution"} icon="warning">{bad ? <><p className="strong">{p.lastError || "This database stopped by itself."}</p><p>Apps may not be able to reach it. The logs show what happened each time.</p></> : <><p className="strong">Apps cannot reach this database while it is stopped.</p><p>Your data is safe. Start it whenever you need it.</p></>}</Note>}
          <div className="addr-bar"><code>{p.url}</code><Button icon="copy" onClick={() => copyText(p.url, toast)}>Copy address</Button></div>
          <dl className="facts">
            <div><dt>{on ? "Running for" : "Last ran"}</dt><dd>{on ? formatUptime(p.uptimeSeconds) : "Earlier"}</dd></div>
            <div><dt>Size on disk</dt><dd>{formatBytes(p.diskBytes)}</dd></div>
            <div><dt>Last backup</dt><dd>{p.lastBackupAt ? <TimeText iso={p.lastBackupAt} /> : "Never"}</dd></div>
            <div><dt>PocketBase</dt><dd>{p.version}{p.testedVersion ? "" : " untested"}</dd></div>
          </dl>
        </div>
      </section>
      <div className="cols">
        {next.length > 0 && (
          <section className="stack">
            <h2>Next for this project</h2>
            <div className="list">
              {next.map((item) => (
                <Link key={item.title} className="item" style={{ textDecoration: "none", color: "inherit" }} to={item.to}>
                  <Icon name={item.icon} /><span className="grow"><span className="strong" style={{ display: "block" }}>{item.title}</span><span className="small soft">{item.detail}</span></span><Icon name="right" />
                </Link>
              ))}
            </div>
          </section>
        )}
        <section className="stack">
          <h2>Recent activity</h2>
          <div className="list plain">
            {(audit.data || []).length === 0 && <p className="soft">Nothing recorded yet.</p>}
            {audit.data?.map((entry) => (
              <div className="item" key={entry.id}>
                <Icon name="clock" />
                <span className="grow">{activitySentence(entry.action, entry.projectSlug, entry.detail)}<br /><span className="small code soft">{entry.action}</span></span>
                <time className="soft" dateTime={entry.at} title={entry.at}>{saidTime(entry.at)}</time>
              </div>
            ))}
          </div>
        </section>
      </div>
      {stop && <Dialog title={`Stop ${p.name}?`} confirm="Stop database" onClose={() => setStop(false)} onConfirm={() => { setStop(false); act.mutate("stop") }}><p>Apps that use it will not be able to read or save anything until you start it again. Your data stays where it is.</p></Dialog>}
    </div>
  )
}

export function ConnectPage() {
  const project = useProject()
  const { slug = "" } = useParams()
  const toast = useToast()
  const [tab, setTab] = useState("JavaScript")
  const [show, setShow] = useState(false)
  const creds = useQuery({ queryKey: ["creds", slug], queryFn: () => api<{ email: string; password: string; url: string }>(`/api/projects/${slug}/credentials`), enabled: show })
  const skeleton = useShowSkeleton(project.isLoading)
  const p = project.data
  if (skeleton) return <Skeleton />
  if (!p) return project.isLoading ? null : <ErrorNote error={project.error} />
  const local = p.url.includes("localhost") || p.url.includes("127.0.0.1")
  const js = `import PocketBase from "pocketbase"\n\nconst pb = new PocketBase(import.meta.env.VITE_POCKETBASE_URL)\nconst records = await pb.collection("posts").getList(1, 20)`
  const fetchCode = `const res = await fetch(${JSON.stringify(p.url + "/api/collections/posts/records")})\nconst data = await res.json()`
  const code = tab === "JavaScript" ? js : fetchCode
  return (
    <div className="stack-lg" style={{ maxWidth: 820 }}>
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Connect an app</h1><p className="soft measure">Three things to paste into the app that will use this database.</p></div></header>
      {local && <Note kind="caution" icon="warning"><p className="strong">This address only works on this computer.</p><p>An app hosted somewhere else will not reach it. Give the project a public address first.</p></Note>}
      {visualStatus(p) !== "running" && <Note kind="caution" icon="warning"><p className="strong">This database is not running.</p><p>You can copy everything now, but the app will not connect until you start it.</p></Note>}
      <ol className="steps">
        <li><div><h2>Copy the address</h2><CodeCopy id="c1" text={p.url} /></div></li>
        <li><div><h2>Add it to the app’s .env file</h2><CodeCopy id="c2" text={`VITE_POCKETBASE_URL=${p.url}`} /><p className="small soft">The VITE_ prefix is for Vite apps. Other frameworks use their own prefix.</p></div></li>
        <li><div>
          <h2>Read some records</h2>
          <div className="tabs" role="group" aria-label="Code example">
            {["JavaScript", "Fetch"].map((item) => <button key={item} type="button" aria-pressed={tab === item} onClick={() => setTab(item)}>{item}</button>)}
          </div>
          {tab === "JavaScript" && <CodeCopy id="c3" text="npm install pocketbase" />}
          <CodeCopy id="c4" text={code} />
          <p className="small soft">Replace posts with the name of one of your tables.</p>
        </div></li>
      </ol>
      <Panel>
        <div className="row"><Icon name="lock" /><h2>Superuser sign-in</h2></div>
        <p className="measure">This account can read and change everything in {p.name}. Use it in the PocketBase admin or on a server. Never put it in code that runs in a browser.</p>
        <div className="addr-bar"><code>{p.superuserEmail}</code><Button icon="copy" onClick={() => copyText(p.superuserEmail, toast)}>Copy email</Button></div>
        <div className="addr-bar"><code>{show && creds.data ? creds.data.password : "••••••••••••"}</code><Button icon={show ? "eye-off" : "eye"} onClick={() => setShow((value) => !value)}>{show ? "Hide" : "Show password"}</Button></div>
        {show && creds.isError && <ErrorNote error={creds.error} />}
      </Panel>
    </div>
  )
}

function CodeCopy({ text }: { id: string; text: string }) {
  const toast = useToast()
  return <div className="codewrap"><pre className="codebox" tabIndex={0}>{text}</pre><Button icon="copy" onClick={() => copyText(text, toast)}>Copy</Button></div>
}

export function LogsPage() {
  const { slug = "" } = useParams()
  const [filter, setFilter] = useState("All")
  const [query, setQuery] = useState("")
  const [paused, setPaused] = useState(false)
  const [cleared, setCleared] = useState(false)
  const [lines, setLines] = useState<{ at: string; stream: string; text: string }[]>([])
  const [error, setError] = useState("")
  useEffect(() => {
    if (paused) return
    const source = new EventSource(`/api/projects/${slug}/logs/stream`)
    source.onmessage = (event) => {
      const line = JSON.parse(event.data) as { at: string; stream: string; text: string }
      setLines((prev) => [...prev, line].slice(-1000))
      setCleared(false)
    }
    source.onerror = () => setError("The log stream disconnected.")
    return () => source.close()
  }, [slug, paused])
  const shown = (cleared ? [] : lines).map((line) => ({ ...parseLog(line.text, line.at, line.stream), at: line.at })).filter((line) => (filter === "All" || line.level === "Error") && line.raw.toLowerCase().includes(query.toLowerCase())).slice().reverse()
  return (
    <div className="stack">
      <header className="head">
        <div className="stack-sm"><h1 tabIndex={-1}>Logs</h1><p className="soft measure">{paused ? "Paused. New lines are waiting." : "Live. The newest line is at the top."}</p></div>
        <div className="row">
          <Button icon={paused ? "play" : "pause"} onClick={() => setPaused((value) => !value)}>{paused ? "Resume" : "Pause"}</Button>
          <Button onClick={() => setCleared(true)}>Clear view</Button>
        </div>
      </header>
      {error && <Note kind="danger" icon="warning"><p className="strong">{error}</p><p>The lines already on screen stay here.</p></Note>}
      <div className="row row-wide">
        <div className="tabs" role="group" aria-label="Show">
          {["All", "Errors"].map((item) => <button key={item} type="button" aria-pressed={filter === item} onClick={() => setFilter(item)}>{item}</button>)}
        </div>
        <div className="searchbox"><Icon name="search" /><label className="sr" htmlFor="logq">Search logs</label><input id="logq" className="input" placeholder="Search logs" value={query} onChange={(event) => setQuery(event.target.value)} /></div>
      </div>
      <div className="logbox" tabIndex={0} role="region" aria-label="Log lines">
        {shown.length === 0 && <p className="soft" style={{ padding: 12 }}>{cleared ? "View cleared. New lines will appear here. The log file on the server is untouched." : filter === "Errors" && !query ? "No errors. That is good news." : "No lines match."}</p>}
        {shown.map((line, index) => (
          <div className="logline" data-kind={line.level === "Error" ? "error" : "info"} key={`${line.at}-${index}`}>
            <time className="soft" dateTime={line.at} title={line.at}>{line.time || saidTime(line.at)}</time>
            <span className={line.level === "Error" ? "status-problem strong" : "soft"}>{line.level}</span>
            <span>{line.message}{line.message !== line.raw && <><br /><span className="small soft">{line.raw}</span></>}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function SettingsPage() {
  const { slug = "" } = useParams()
  const navigate = useNavigate()
  const project = useProject()
  const qc = useQueryClient()
  const toast = useToast()
  const [clone, setClone] = useState(false)
  const [upgrade, setUpgrade] = useState(false)
  const [remove, setRemove] = useState(false)
  const p = project.data
  const skeleton = useShowSkeleton(project.isLoading)
  const color = useMutation({
    mutationFn: (next: string) => api(`/api/projects/${slug}/color`, { method: "POST", body: JSON.stringify({ color: next }) }),
    onSuccess: async () => { toast("Color changed"); await qc.invalidateQueries({ queryKey: ["project", slug] }) },
  })
  const auto = useMutation({
    mutationFn: (enabled: boolean) => api(`/api/projects/${slug}/automigrate`, { method: "POST", body: JSON.stringify({ enabled }) }),
    onSuccess: async () => qc.invalidateQueries({ queryKey: ["project", slug] }),
  })
  if (skeleton) return <Skeleton />
  if (!p) return project.isLoading ? null : <ErrorNote error={project.error} />
  return (
    <div className="stack-lg" style={{ maxWidth: 720 }}>
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Settings</h1></div></header>
      <Panel title="Project">
        <fieldset className="swatches">
          <legend>Color</legend>
          {COLORS.map((item) => (
            <label key={item}><input type="radio" name="col" value={item} checked={(p.color || "ochre") === item} aria-label={item} onChange={() => color.mutate(item)} /><Glyph color={item} /></label>
          ))}
        </fieldset>
        <p className="small soft">The color shows in the sidebar and project list, so you can tell at a glance which database you are in. This one is {envLabel(p.environment)}.</p>
        <div><Button icon="clone" onClick={() => setClone(true)}>Clone this project</Button></div>
        <ErrorNote error={color.error} />
      </Panel>
      <Panel title="PocketBase version">
        <p>This project runs {p.version}. Other projects keep their own version.</p>
        <div><Button onClick={() => setUpgrade(true)}>Change version</Button></div>
      </Panel>
      <Panel title="Automigrations">
        <Switch checked={p.automigrate} onChange={(enabled) => auto.mutate(enabled)}>Record changes made in the PocketBase admin</Switch>
        <p className="soft measure">When you edit a table there, a migration file is written for you. It shows up under Migrations.</p>
        <ErrorNote error={auto.error} />
      </Panel>
      <Panel danger title="Delete project">
        <p className="measure">{p.name} stays in Recently deleted for 7 days. You can bring it back from Projects until then.</p>
        <div><Button kind="danger" icon="trash" onClick={() => setRemove(true)}>Delete project</Button></div>
      </Panel>
      {clone && <NewProject cloneFrom={slug} onClose={() => setClone(false)} />}
      {upgrade && <UpgradeDialog slug={slug} current={p.version} onClose={() => setUpgrade(false)} />}
      {remove && <DeleteDialog slug={slug} name={p.name} onClose={() => setRemove(false)} onDone={() => navigate("/")} />}
    </div>
  )
}

function UpgradeDialog({ slug, current, onClose }: { slug: string; current: string; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const releases = useQuery({ queryKey: ["releases"], queryFn: () => api<{ releases: { version: string; tested: boolean }[] }>("/api/releases") })
  const [version, setVersion] = useState("")
  const [typed, setTyped] = useState("")
  const [saveCopy, setSaveCopy] = useState(true)
  const chosen = releases.data?.releases.find((item) => item.version === version)
  const upgrade = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/upgrade`, { method: "POST", body: JSON.stringify({ version, confirm: slug, confirmVersion: typed, saveCopy: chosen && !chosen.tested ? true : saveCopy }) }),
    onSuccess: async () => { toast("Version changed"); await qc.invalidateQueries({ queryKey: ["project", slug] }); onClose() },
  })
  return (
    <Dialog title="Change PocketBase version" confirm={upgrade.isPending ? "Changing version" : "Change version"} match={slug} busy={upgrade.isPending} disabled={!version} onClose={onClose} onConfirm={() => upgrade.mutate()}>
      <Field label="Version">
        <select className="select" value={version} onChange={(event) => setVersion(event.target.value)}>
          <option value="">Choose a version</option>
          {releases.data?.releases.map((item) => <option key={item.version} value={item.version}>{item.version}{item.tested ? "" : " untested"}{item.version === current ? " current" : ""}</option>)}
        </select>
      </Field>
      {chosen && !chosen.tested && <Field label="Type the version name"><input className="input code" value={typed} onChange={(event) => setTyped(event.target.value)} /></Field>}
      <p>{slug} will restart and be unreachable for a few seconds.</p>
      <label className="check"><input type="checkbox" checked={chosen && !chosen.tested ? true : saveCopy} disabled={!!chosen && !chosen.tested} onChange={(event) => setSaveCopy(event.target.checked)} /><span><span className="strong">Save a copy first</span><br /><span className="small soft">You can restore it from Backups if something goes wrong.</span></span></label>
      <ErrorNote error={upgrade.error} />
    </Dialog>
  )
}

function DeleteDialog({ slug, name, onClose, onDone }: { slug: string; name: string; onClose: () => void; onDone: () => void }) {
  const del = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/delete`, { method: "POST", body: JSON.stringify({ confirm: slug }) }),
    onSuccess: onDone,
  })
  return (
    <Dialog title={`Delete ${name}?`} confirm={del.isPending ? "Deleting project" : "Delete project"} danger match={slug} busy={del.isPending} onClose={onClose} onConfirm={() => del.mutate()}>
      <p>{name} stays in Recently deleted for 7 days. Bring it back from Projects before then, or it is removed from this server.</p>
      <ErrorNote error={del.error} />
    </Dialog>
  )
}
