import { FormEvent, useState } from "react"
import { Link, Navigate, useLocation, useNavigate, useSearchParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ApiError, api, formatBytes, slugify, type Project, type SetupStatus } from "../api"
import { Button, COLORS, Dialog, ErrorNote, Field, Glyph, Icon, Mark, Note, Skeleton, Status, Tag, TimeText, useShowSkeleton, useToast } from "../components/ui"
import { visualStatus } from "../components/Shell"

export function Boot({ children }: { children: React.ReactNode }) {
  const status = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup/status") })
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<{ email: string; totpEnabled: boolean }>("/api/me"), retry: false })
  const waiting = useShowSkeleton(status.isLoading || me.isLoading)
  if (status.isLoading || me.isLoading) return waiting ? <main className="gate"><Skeleton /></main> : null
  if (status.data?.needsSetup) return <Navigate to="/setup" replace />
  if (me.isError) return <Navigate to="/login" replace />
  return children
}

export function SetupPage() {
  const status = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup/status") })
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const linked = params.get("token") || ""
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [again, setAgain] = useState("")
  const [token, setToken] = useState(linked)
  const [formError, setFormError] = useState("")
  const save = useMutation({
    mutationFn: () => api("/api/setup", { method: "POST", body: JSON.stringify({ token, email, password }) }),
    onSuccess: async () => {
      await qc.invalidateQueries()
      navigate("/")
    },
  })
  if (status.data && !status.data.needsSetup && !save.isPending && !save.isSuccess) return <Navigate to="/login" replace />
  const submit = (event: FormEvent) => {
    event.preventDefault()
    const message = !email.includes("@") ? "Enter your email address." : password.length < 12 ? "Use at least 12 characters for the password." : password !== again ? "The two passwords are different." : !token ? "The setup link is missing its token." : ""
    setFormError(message)
    if (!message) save.mutate()
  }
  const error = formError || (save.error instanceof Error ? save.error.message : "")
  return (
    <main className="gate">
      <form className="gate-box" onSubmit={submit} noValidate>
        <Mark />
        <div className="stack-sm">
          <h1 tabIndex={-1}>Set up your panel</h1>
          <p className="soft">Create the one account that manages every database on this server. You only do this once.</p>
        </div>
        {!linked && <Field label="Setup token" hint="The setup link is printed in the log when myOpenBase starts."><input className="input" value={token} onChange={(event) => setToken(event.target.value)} autoComplete="off" /></Field>}
        <Field label="Email"><input className="input" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} /></Field>
        <Field label="Password" hint="At least 12 characters. A short sentence works well."><input className="input" type="password" autoComplete="new-password" value={password} onChange={(event) => setPassword(event.target.value)} /></Field>
        <Field label="Password again"><input className="input" type="password" autoComplete="new-password" value={again} onChange={(event) => setAgain(event.target.value)} /></Field>
        <p className="error" role="alert" hidden={!error}>{error}</p>
        <Button kind="primary" block type="submit" disabled={save.isPending}>{save.isPending ? "Creating account" : "Create account"}</Button>
      </form>
    </main>
  )
}

export function LoginPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const state = location.state as { from?: string; signedOut?: boolean } | null
  const qc = useQueryClient()
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [code, setCode] = useState("")
  const [needCode, setNeedCode] = useState(false)
  const login = useMutation({
    mutationFn: () => api("/api/login", { method: "POST", body: JSON.stringify({ email, password, code }) }),
    onSuccess: async () => {
      await qc.invalidateQueries()
      const from = state?.from
      navigate(from && from.startsWith("/") && !from.startsWith("//") ? from : "/")
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "totp_required") setNeedCode(true)
    },
  })
  const error = login.error instanceof ApiError && login.error.code === "totp_required" ? "" : login.error instanceof Error ? login.error.message : ""
  return (
    <main className="gate">
      <form className="gate-box" onSubmit={(event) => { event.preventDefault(); login.mutate() }}>
        <Mark />
        <div className="stack-sm">
          <h1 tabIndex={-1}>Sign in to myOpenBase</h1>
          <p className="soft">Databases without the drama.</p>
        </div>
        <Field label="Email"><input className="input" type="email" autoComplete="username" value={email} onChange={(event) => setEmail(event.target.value)} required /></Field>
        <Field label="Password"><input className="input" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required /></Field>
        {needCode && <Field label="Authenticator code"><input className="input" inputMode="numeric" autoComplete="one-time-code" value={code} onChange={(event) => setCode(event.target.value)} autoFocus /></Field>}
        {state?.signedOut && <Note kind="caution" icon="info"><p>You were signed out. Sign in to continue.</p></Note>}
        <p className="error" role="alert" hidden={!error}>{error}</p>
        <Button kind="primary" block type="submit" disabled={login.isPending}>{login.isPending ? "Signing in" : "Sign in"}</Button>
        <p className="small soft">Locked out? Stop myOpenBase and run myopenbase reset-admin. It prints a new setup link.</p>
      </form>
    </main>
  )
}

export function HomePage() {
  const projects = useQuery({ queryKey: ["projects"], queryFn: () => api<Project[]>("/api/projects"), refetchInterval: 5000 })
  const trash = useQuery({ queryKey: ["trash"], queryFn: () => api<{ slug: string; name: string; deletedAt: string; purgeAt: string }[]>("/api/trash") })
  const [open, setOpen] = useState(false)
  const skeleton = useShowSkeleton(projects.isLoading)
  const list = projects.data || []
  const running = list.filter((project) => visualStatus(project) === "running").length
  const attention = list.filter((project) => visualStatus(project) === "problem").length
  return (
    <div className="stack-lg">
      {projects.isError && projects.data && <Note kind="danger" icon="warning"><p className="strong">The panel cannot be reached.</p><p>Showing projects from <TimeStamp iso={new Date(projects.dataUpdatedAt).toISOString()} />.</p></Note>}
      <header className="head">
        <div className="stack-sm">
          <h1 tabIndex={-1}>Projects</h1>
          {list.length > 0 && <p className="soft measure">{running} of {list.length} running.{attention ? ` ${attention} needs attention.` : ""}</p>}
        </div>
        {list.length > 0 && <div className="row"><Button kind="primary" icon="plus" onClick={() => setOpen(true)}>New project</Button></div>}
      </header>
      {projects.isError && !projects.data && <ErrorNote error={projects.error} />}
      {skeleton && <Skeleton />}
      {projects.data && list.length === 0 && (
        <div className="empty">
          <Mark />
          <h2>Create your first database</h2>
          <p className="soft measure">Each project gets its own PocketBase, kept apart from the others. It takes a few seconds.</p>
          <Button kind="primary" icon="plus" onClick={() => setOpen(true)}>New project</Button>
        </div>
      )}
      {list.length > 0 && (
        <ul className="pockets">
          {list.map((project) => {
            const status = visualStatus(project)
            return (
              <li key={project.slug} className="pocket" data-status={status} style={{ ["--pocket" as string]: `var(--pocket-${project.color || "ochre"})` }}>
                <span className="pocket-tab" />
                <div className="pocket-front">
                  <div className="stack-sm">
                    <div className="row between" style={{ flexWrap: "nowrap" }}>
                      <h2 style={{ font: "var(--type-subheading)", fontSize: "1.25rem" }}><Link className="pocket-name" to={`/p/${project.slug}`}>{project.name}</Link></h2>
                      <Tag>{project.environment === "prod" ? "Production" : project.environment === "staging" ? "Staging" : "Development"}</Tag>
                    </div>
                    <p className="small soft">{status === "problem" && project.lastError ? project.lastError : project.lastBackupAt ? <>Last backup <TimeText iso={project.lastBackupAt} /></> : "No backups yet"}</p>
                  </div>
                  <div className="row between pocket-foot">
                    <Status status={status} />
                    {status === "stopped" ? <StartButton project={project} /> : <span className="small soft">{formatBytes(project.diskBytes)}</span>}
                  </div>
                </div>
              </li>
            )
          })}
        </ul>
      )}
      {trash.data && trash.data.length > 0 && (
        <section className="stack">
          <h2>Recently deleted</h2>
          <ul className="list">
            {trash.data.map((item) => <TrashRow key={item.slug} item={item} />)}
          </ul>
        </section>
      )}
      {open && <NewProject onClose={() => setOpen(false)} />}
    </div>
  )
}

function TimeStamp({ iso }: { iso: string }) {
  return <TimeText iso={iso} />
}

function StartButton({ project }: { project: Project }) {
  const qc = useQueryClient()
  const toast = useToast()
  const start = useMutation({
    mutationFn: () => api(`/api/projects/${project.slug}/start`, { method: "POST", body: "{}" }),
    onSuccess: async () => {
      toast(`${project.name} is running`)
      await qc.invalidateQueries({ queryKey: ["projects"] })
    },
  })
  return <Button icon="play" disabled={start.isPending} onClick={() => start.mutate()}>{start.isPending ? "Starting" : "Start"}<span className="sr"> {project.name}</span></Button>
}

function TrashRow({ item }: { item: { slug: string; name: string; purgeAt: string } }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [confirm, setConfirm] = useState(false)
  const restore = useMutation({
    mutationFn: () => api(`/api/trash/${item.slug}/restore`, { method: "POST", body: "{}" }),
    onSuccess: async () => { toast(`${item.name} is back`); await qc.invalidateQueries() },
  })
  const forever = useMutation({
    mutationFn: () => api(`/api/trash/${item.slug}`, { method: "DELETE" }),
    onSuccess: async () => { setConfirm(false); await qc.invalidateQueries({ queryKey: ["trash"] }) },
  })
  return (
    <li className="item">
      <Icon name="trash" />
      <div className="grow"><p className="strong">{item.name}</p><p className="small soft">Removed forever after <TimeText iso={item.purgeAt} />.</p></div>
      <Button onClick={() => restore.mutate()} disabled={restore.isPending}>Bring back</Button>
      <Button kind="plain" onClick={() => setConfirm(true)} disabled={forever.isPending}>Delete forever</Button>
      {confirm && (
        <Dialog title={`Delete ${item.name} forever?`} confirm={forever.isPending ? "Deleting forever" : "Delete forever"} danger match={item.name} busy={forever.isPending} onClose={() => setConfirm(false)} onConfirm={() => forever.mutate()}>
          <p>{item.name} will be removed from this server. This cannot be undone.</p>
          <ErrorNote error={forever.error} />
        </Dialog>
      )}
    </li>
  )
}

export function NewProject({ onClose, cloneFrom }: { onClose: () => void; cloneFrom?: string }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const releases = useQuery({ queryKey: ["releases"], queryFn: () => api<{ releases: { version: string; tested: boolean }[]; defaultVersion: string }>("/api/releases") })
  const [name, setName] = useState("")
  const [slug, setSlug] = useState("")
  const [touched, setTouched] = useState(false)
  const [environment, setEnvironment] = useState("dev")
  const [version, setVersion] = useState("")
  const [color, setColor] = useState("ochre")
  const [error, setError] = useState("")
  const chosen = version || releases.data?.defaultVersion || "0.40.6"
  const submit = useMutation({
    mutationFn: () => {
      const body = { name, slug: slug || slugify(name), environment, version: chosen, color }
      const path = cloneFrom ? `/api/projects/${cloneFrom}/clone` : "/api/projects"
      return api<Project>(path, { method: "POST", body: JSON.stringify(body) })
    },
    onSuccess: async (project) => {
      await qc.invalidateQueries({ queryKey: ["projects"] })
      navigate(`/p/${project.slug}`)
    },
  })
  const onSubmit = () => {
    const value = slug || slugify(name)
    const message = !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(value) ? "Use small letters, numbers and single hyphens, like my-project." : ""
    setError(message || (submit.error instanceof Error ? submit.error.message : ""))
    if (!message) submit.mutate()
  }
  return (
    <Dialog title={cloneFrom ? `Clone ${cloneFrom}` : "New project"} confirm={submit.isPending ? (cloneFrom ? "Cloning project" : "Creating project") : (cloneFrom ? "Clone project" : "Create project")} busy={submit.isPending} onClose={onClose} onConfirm={onSubmit}>
      <Field label="Name" hint="Small letters, numbers and hyphens. It becomes part of the address." error={error || (submit.error instanceof Error ? submit.error.message : "")}>
        <input className="input" value={name} autoFocus autoComplete="off" spellCheck={false} onChange={(event) => { setName(event.target.value); if (!touched) setSlug(slugify(event.target.value)) }} />
      </Field>
      <Field label="Address">
        <input className="input code" value={slug} onChange={(event) => { setTouched(true); setSlug(slugify(event.target.value)) }} />
      </Field>
      <Field label="Environment">
        <select className="select" value={environment} onChange={(event) => setEnvironment(event.target.value)}>
          <option value="dev">Development</option>
          <option value="staging">Staging</option>
          <option value="prod">Production</option>
        </select>
      </Field>
      {!cloneFrom && (
        <Field label="PocketBase version">
          <select className="select" value={chosen} onChange={(event) => setVersion(event.target.value)}>
            {(releases.data?.releases || [{ version: chosen, tested: true }]).map((item) => <option key={item.version} value={item.version}>{item.version}{item.tested ? "" : " untested"}</option>)}
          </select>
        </Field>
      )}
      <fieldset className="swatches">
        <legend>Color</legend>
        {COLORS.map((item) => (
          <label key={item}>
            <input type="radio" name="color" value={item} checked={color === item} aria-label={item} onChange={() => setColor(item)} />
            <Glyph color={item} />
          </label>
        ))}
      </fieldset>
    </Dialog>
  )
}
