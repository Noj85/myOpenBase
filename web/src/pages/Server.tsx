import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, formatBytes } from "../api"
import { Button, ErrorNote, Field, Note, Panel, Skeleton, useShowSkeleton, useToast } from "../components/ui"

type Dns = { ok: boolean; dev: boolean; host: string; resolved: string[]; serverIP: string; wildcard?: string; error?: string }
type Offsite = { endpoint: string; bucket: string; region: string; prefix: string; accessKey: string; secret?: string; secretSet: boolean; useSSL: boolean }
type Notify = { webhook: string; host: string; port: number; user: string; password?: string; passwordSet: boolean; from: string; to: string }

export function ServerPage() {
  const qc = useQueryClient()
  const toast = useToast()
  const status = useQuery({ queryKey: ["server"], queryFn: () => api<{ version: string; diskFree: number; diskTight: boolean }>("/api/server") })
  const dns = useQuery({ queryKey: ["dns"], queryFn: () => api<Dns>("/api/dns-check") })
  const offsite = useQuery({ queryKey: ["offsite"], queryFn: () => api<Offsite>("/api/offsite") })
  const notify = useQuery({ queryKey: ["notify"], queryFn: () => api<Notify>("/api/notify") })
  const skeleton = useShowSkeleton(status.isLoading || offsite.isLoading || notify.isLoading)
  return (
    <div className="stack-lg" style={{ maxWidth: 720 }}>
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Server</h1><p className="soft measure">This panel, the disk it lives on, and where copies go if the server is lost.</p></div></header>
      {skeleton && <Skeleton />}
      {status.isError && status.data && <Note kind="danger" icon="warning"><p className="strong">The panel cannot be reached.</p><p>The numbers below are the last ones that loaded.</p></Note>}
      {status.data && (
        <Panel title="This server">
          <p>myOpenBase {status.data.version || "dev"}.</p>
          <p>{formatBytes(status.data.diskFree)} free on the disk that holds the projects.</p>
          {status.data.diskTight && <Note kind="danger" icon="warning"><p className="strong">Free disk space is under 15 percent.</p><p>Save a copy somewhere else before the disk fills up.</p></Note>}
        </Panel>
      )}
      {dns.data && (
        <Panel title="Addresses">
          {dns.data.dev ? <p>This is a local server. Projects are reached at studio.localhost and at each project name followed by .localhost.</p> : (
            <>
              <p className="code">{dns.data.host}</p>
              <p className="code">{dns.data.wildcard}</p>
              {dns.data.ok ? <Note kind="ok" icon="check"><p>Both names point at this server.</p></Note> : <Note kind="caution" icon="warning"><p className="strong">These names do not point at this server yet.</p><p>{dns.data.error ? dns.data.error : `At the domain registrar, point ${dns.data.host} and ${dns.data.wildcard} at ${dns.data.serverIP || "this server's address"}.`}</p></Note>}
            </>
          )}
        </Panel>
      )}
      {offsite.data && <OffsiteForm initial={offsite.data} onSaved={() => { toast("Off-site copies saved"); void qc.invalidateQueries({ queryKey: ["offsite"] }) }} />}
      {notify.data && <NotifyForm initial={notify.data} onSaved={() => { toast("Alerts saved"); void qc.invalidateQueries({ queryKey: ["notify"] }) }} />}
    </div>
  )
}

function OffsiteForm({ initial, onSaved }: { initial: Offsite; onSaved: () => void }) {
  const [form, setForm] = useState(initial)
  const save = useMutation({
    mutationFn: () => api("/api/offsite", { method: "PUT", body: JSON.stringify(form) }),
    onSuccess: onSaved,
  })
  const test = useMutation({ mutationFn: () => api("/api/offsite/test", { method: "POST", body: "{}" }) })
  const set = (key: keyof Offsite, value: string | boolean) => setForm((current) => ({ ...current, [key]: value }))
  return (
    <Panel title="Off-site copies">
      <p className="soft measure">Checked zip files are copied to an S3-compatible bucket. The secret is stored encrypted and is not shown again.</p>
      <Field label="Endpoint"><input className="input" value={form.endpoint} onChange={(event) => set("endpoint", event.target.value)} /></Field>
      <Field label="Bucket"><input className="input" value={form.bucket} onChange={(event) => set("bucket", event.target.value)} /></Field>
      <Field label="Region"><input className="input" value={form.region} onChange={(event) => set("region", event.target.value)} /></Field>
      <Field label="Prefix"><input className="input" value={form.prefix} onChange={(event) => set("prefix", event.target.value)} /></Field>
      <Field label="Access key"><input className="input" value={form.accessKey} onChange={(event) => set("accessKey", event.target.value)} /></Field>
      <Field label="Secret" hint={form.secretSet ? "A secret is already saved. Leave this blank to keep it." : "Required before a test."}><input className="input" type="password" value={form.secret || ""} onChange={(event) => set("secret", event.target.value)} /></Field>
      <label className="check"><input type="checkbox" checked={form.useSSL} onChange={(event) => set("useSSL", event.target.checked)} /><span>Use HTTPS</span></label>
      <div className="row"><Button kind="primary" onClick={() => save.mutate()} disabled={save.isPending}>Save bucket</Button><Button onClick={() => test.mutate()} disabled={test.isPending}>Test bucket</Button></div>
      {test.isSuccess && <p className="soft">The test file went up and came back down.</p>}
      <ErrorNote error={save.error || test.error} />
    </Panel>
  )
}

function NotifyForm({ initial, onSaved }: { initial: Notify; onSaved: () => void }) {
  const [form, setForm] = useState(initial)
  const save = useMutation({
    mutationFn: () => api("/api/notify", { method: "PUT", body: JSON.stringify(form) }),
    onSuccess: onSaved,
  })
  const set = (key: keyof Notify, value: string | number) => setForm((current) => ({ ...current, [key]: value }))
  return (
    <Panel title="Alerts">
      <p className="soft measure">One message per event each hour, when a project stops by itself, a copy fails, or the disk is tight. Leave both blank and nothing is sent.</p>
      <Field label="Webhook"><input className="input" value={form.webhook} onChange={(event) => set("webhook", event.target.value)} /></Field>
      <Field label="SMTP host"><input className="input" value={form.host} onChange={(event) => set("host", event.target.value)} /></Field>
      <Field label="Port"><input className="input" type="number" value={form.port || 587} onChange={(event) => set("port", Number(event.target.value))} /></Field>
      <Field label="User"><input className="input" value={form.user} onChange={(event) => set("user", event.target.value)} /></Field>
      <Field label="Password" hint={form.passwordSet ? "A password is already saved. Leave this blank to keep it." : ""}><input className="input" type="password" value={form.password || ""} onChange={(event) => set("password", event.target.value)} /></Field>
      <Field label="From"><input className="input" value={form.from} onChange={(event) => set("from", event.target.value)} /></Field>
      <Field label="To"><input className="input" value={form.to} onChange={(event) => set("to", event.target.value)} /></Field>
      <div><Button onClick={() => save.mutate()} disabled={save.isPending}>Save alerts</Button></div>
      <ErrorNote error={save.error} />
    </Panel>
  )
}
