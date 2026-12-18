import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api } from "../api"
import { activitySentence, saidTime } from "../text"
import { Button, Dialog, ErrorNote, Field, Icon, Panel, Skeleton, TimeText, useShowSkeleton, useToast } from "../components/ui"

export function AccountPage() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<{ email: string; totpEnabled: boolean }>("/api/me") })
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: () => api<{ id: string; ip: string; createdAt: string; lastSeen: string; current: boolean }[]>("/api/account/sessions") })
  const navigate = useNavigate()
  const qc = useQueryClient()
  const toast = useToast()
  const skeleton = useShowSkeleton(me.isLoading)
  const [secret, setSecret] = useState("")
  const [url, setUrl] = useState("")
  const [code, setCode] = useState("")
  const [password, setPassword] = useState("")
  const [change, setChange] = useState(false)
  const begin = useMutation({
    mutationFn: () => api<{ secret: string; url: string }>("/api/totp/begin", { method: "POST", body: "{}" }),
    onSuccess: (data) => { setSecret(data.secret); setUrl(data.url) },
  })
  const enable = useMutation({
    mutationFn: () => api("/api/totp/enable", { method: "POST", body: JSON.stringify({ code }) }),
    onSuccess: async () => { toast("Authenticator is on"); setSecret(""); await qc.invalidateQueries({ queryKey: ["me"] }) },
  })
  const disable = useMutation({
    mutationFn: () => api("/api/totp/disable", { method: "POST", body: JSON.stringify({ password, code }) }),
    onSuccess: async () => { toast("Authenticator is off"); await qc.invalidateQueries({ queryKey: ["me"] }) },
  })
  const logout = useMutation({
    mutationFn: () => api("/api/logout", { method: "POST", body: "{}" }),
    onSuccess: () => { void qc.clear(); navigate("/login") },
  })
  const everywhere = useMutation({
    mutationFn: () => api("/api/account/sessions/logout", { method: "POST", body: "{}" }),
    onSuccess: () => { void qc.clear(); navigate("/login") },
  })
  const revoke = useMutation({
    mutationFn: (id: string) => api(`/api/account/sessions/${id}`, { method: "DELETE" }),
    onSuccess: async () => qc.invalidateQueries({ queryKey: ["sessions"] }),
  })
  return (
    <div className="stack-lg" style={{ maxWidth: 720 }}>
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Account</h1><p className="soft measure">You are the only administrator of this panel.</p></div></header>
      {skeleton && <Skeleton />}
      {me.data && !me.data.totpEnabled && (
        <Panel title="Protect your sign-in">
          <p className="measure">This panel holds every database. Add a code from an authenticator app, so a password alone is not enough to get in.</p>
          {!secret && <div><Button kind="primary" icon="shield" onClick={() => begin.mutate()}>Set up authenticator</Button></div>}
          {secret && <p className="code">{secret}</p>}
          {url && <p className="small soft code">{url}</p>}
          {secret && (
            <form className="row" onSubmit={(event) => { event.preventDefault(); enable.mutate() }}>
              <Field label="Code from the app"><input className="input" inputMode="numeric" value={code} onChange={(event) => setCode(event.target.value)} /></Field>
              <Button kind="primary" type="submit">Turn on authenticator</Button>
            </form>
          )}
          <ErrorNote error={begin.error || enable.error} />
        </Panel>
      )}
      {me.data?.totpEnabled && (
        <Panel title="Authenticator is on">
          <p className="measure">A password alone is not enough to sign in.</p>
          <form className="stack" onSubmit={(event) => { event.preventDefault(); disable.mutate() }}>
            <Field label="Password"><input className="input" type="password" value={password} onChange={(event) => setPassword(event.target.value)} /></Field>
            <Field label="Current code"><input className="input" value={code} onChange={(event) => setCode(event.target.value)} /></Field>
            <div><Button type="submit">Turn off authenticator</Button></div>
          </form>
          <ErrorNote error={disable.error} />
        </Panel>
      )}
      <Panel title="Signed in as">
        <p>{me.data?.email}</p>
        <div className="row">
          <Button onClick={() => setChange(true)}>Change password</Button>
          <Button icon="signout" onClick={() => logout.mutate()}>Sign out</Button>
        </div>
      </Panel>
      <section className="stack">
        <div className="row between"><h2>Signed-in devices</h2><Button onClick={() => everywhere.mutate()}>Sign out everywhere</Button></div>
        <ul className="list">
          {(sessions.data || []).map((session) => (
            <li className="item" key={session.id}>
              <Icon name="account" />
              <div className="grow"><p className="strong">{session.current ? "This device" : session.ip || "Another device"}</p><p className="small soft">Last seen {session.lastSeen ? <TimeText iso={session.lastSeen} /> : "just now"}</p></div>
              {!session.current && <Button onClick={() => revoke.mutate(session.id)}>Revoke</Button>}
            </li>
          ))}
        </ul>
        <ErrorNote error={sessions.error || revoke.error} />
      </section>
      {change && <PasswordDialog onClose={() => setChange(false)} />}
    </div>
  )
}

function PasswordDialog({ onClose }: { onClose: () => void }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [current, setCurrent] = useState("")
  const [next, setNext] = useState("")
  const save = useMutation({
    mutationFn: () => api("/api/account/password", { method: "POST", body: JSON.stringify({ current, next }) }),
    onSuccess: () => { void qc.clear(); navigate("/login") },
  })
  return (
    <Dialog title="Change password" confirm="Change password" onClose={onClose} onConfirm={() => save.mutate()}>
      <Field label="Current password"><input className="input" type="password" value={current} onChange={(event) => setCurrent(event.target.value)} /></Field>
      <Field label="New password" hint="At least 12 characters."><input className="input" type="password" value={next} onChange={(event) => setNext(event.target.value)} /></Field>
      <p className="small soft">Every device will be signed out, including this one.</p>
      <ErrorNote error={save.error} />
    </Dialog>
  )
}

export function AuditPage() {
  const audit = useQuery({ queryKey: ["audit"], queryFn: () => api<{ id: number; at: string; action: string; projectSlug: string; detail: string; ip?: string }[]>("/api/audit") })
  const skeleton = useShowSkeleton(audit.isLoading)
  const rows = audit.data || []
  const days: string[] = []
  for (const row of rows) {
    const label = new Date(row.at).toDateString()
    if (!days.includes(label)) days.push(label)
  }
  return (
    <div className="stack-lg" style={{ maxWidth: 820 }}>
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Audit log</h1><p className="soft measure">Everything done from this panel, newest first.</p></div></header>
      {skeleton && <Skeleton />}
      {audit.isError && <ErrorNote error={audit.error} />}
      {audit.data && rows.length === 0 && <p className="soft">No activity yet.</p>}
      {days.map((day) => (
        <section className="stack" key={day}>
          <h2>{day === new Date().toDateString() ? "Today" : day === new Date(Date.now() - 86400000).toDateString() ? "Yesterday" : day}</h2>
          <ul className="list">
            {rows.filter((row) => new Date(row.at).toDateString() === day).map((row) => (
              <li className="item" key={row.id}>
                <Icon name="audit" />
                <div className="grow">
                  <p className="strong">{activitySentence(row.action, row.projectSlug, row.detail)}</p>
                  <p className="code soft">{row.action}{row.ip ? ` ${row.ip}` : ""}</p>
                </div>
                <time className="soft" dateTime={row.at} title={row.at}>{saidTime(row.at)}</time>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}
