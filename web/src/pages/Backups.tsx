import { useEffect, useState } from "react"
import { Link, useParams, useSearchParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api, downloadProjectBackup, formatBytes } from "../api"
import { Button, Dialog, ErrorNote, Field, Icon, Note, Panel, Skeleton, Tag, TimeText, useShowSkeleton, useToast } from "../components/ui"

type Backup = { key: string; size: number; modified: string; checked?: boolean; checkDetail?: string }
type Interval = { id: string; label: string; detail: string; cron: string }
type Settings = { cron: string; cronMaxKeep: number; interval: string; intervals: Interval[] }

export function BackupsPage() {
  const { slug = "" } = useParams()
  const qc = useQueryClient()
  const toast = useToast()
  const list = useQuery({ queryKey: ["backups", slug], queryFn: () => api<Backup[]>(`/api/projects/${slug}/backups`), refetchInterval: 5000 })
  const settings = useQuery({ queryKey: ["backup-settings", slug], queryFn: () => api<Settings>(`/api/projects/${slug}/backups/settings`) })
  const offsite = useQuery({ queryKey: ["offsite"], queryFn: () => api<{ endpoint: string; bucket: string; secretSet: boolean }>("/api/offsite") })
  const [interval, setInterval] = useState("off")
  const [keep, setKeep] = useState(3)
  const [loaded, setLoaded] = useState(false)
  const [restoreKey, setRestoreKey] = useState("")
  const [params, setParams] = useSearchParams()
  const [upload, setUpload] = useState(params.get("upload") === "1")
  const [saveCopy, setSaveCopy] = useState(true)
  const closeUpload = () => {
    setUpload(false)
    if (params.get("upload")) {
      params.delete("upload")
      setParams(params, { replace: true })
    }
  }
  useEffect(() => {
    if (!settings.data || loaded) return
    setInterval(settings.data.interval || "off")
    setKeep(settings.data.cronMaxKeep)
    setLoaded(true)
  }, [settings.data, loaded])
  const intervals = settings.data?.intervals || []
  const chosen = intervals.find((item) => item.id === interval)
  const download = useMutation({
    mutationFn: () => downloadProjectBackup(slug),
    onSuccess: async () => { toast("Copy saved on the server"); await qc.invalidateQueries({ queryKey: ["backups", slug] }) },
  })
  const create = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/backups`, { method: "POST", body: JSON.stringify({}) }),
    onSuccess: async () => { toast("Copy saved on the server"); await qc.invalidateQueries({ queryKey: ["backups", slug] }) },
  })
  const restore = useMutation({
    mutationFn: (key: string) => api(`/api/projects/${slug}/backups/${encodeURIComponent(key)}/restore`, { method: "POST", body: JSON.stringify({ confirm: slug, saveCopy }) }),
    onSuccess: async () => { toast("Copy restored"); setRestoreKey(""); await qc.invalidateQueries({ queryKey: ["project", slug] }) },
  })
  const save = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/backups/settings`, { method: "PUT", body: JSON.stringify({ interval, cron: settings.data?.cron || "", cronMaxKeep: keep }) }),
    onSuccess: async () => { toast(interval === "off" ? "Automatic backups are off" : "Schedule saved"); await qc.invalidateQueries({ queryKey: ["backup-settings", slug] }) },
  })
  const skeleton = useShowSkeleton(list.isLoading)
  const copies = list.data || []
  const off = !offsite.data?.endpoint || !offsite.data.bucket
  return (
    <div className="stack-lg">
      <header className="head">
        <div className="stack-sm">
          <h1 tabIndex={-1}>Backups</h1>
          <p className="soft measure">{interval === "off" || !chosen ? "This project has no automatic backups." : `${chosen.label}. ${keep === 0 ? "Every automatic copy is kept." : `The newest ${keep} automatic copies are kept.`}`}</p>
        </div>
        <div className="row">
          <Button icon="download" disabled={download.isPending} onClick={() => download.mutate()}>{download.isPending ? "Preparing" : "Download now"}</Button>
          <Button kind="primary" icon="plus" disabled={create.isPending} onClick={() => create.mutate()}>{create.isPending ? "Saving" : "Save a copy"}</Button>
        </div>
      </header>
      <Note kind={off ? "caution" : "ok"} icon={off ? "warning" : "check"}>
        <p className="strong">{off ? "Off-site copies are not set up." : "Checked copies also go to the off-site bucket."}</p>
        <p>{off ? <>Turn them on from <Link to="/server">Server</Link> so a lost server does not take the copies with it.</> : "A copy that could not be read stays on this server until you delete it."}</p>
      </Note>
      <ErrorNote error={download.error || create.error || list.error || save.error} />
      {skeleton && <Skeleton />}
      <div className="cols">
        <section className="stack">
          <div className="row between"><h2>Saved copies</h2><Button icon="upload" onClick={() => setUpload(true)}>Upload a copy</Button></div>
          {copies.length === 0 && !list.isLoading && <div className="panel stack-sm"><p className="strong">No copies yet</p><p className="soft">Save one now, or turn on automatic backups and the first will arrive by itself.</p></div>}
          {copies.length > 0 && (
            <ul className="list">
              {copies.map((copy) => (
                <li className="item" key={copy.key}>
                  <Icon name="backups" />
                  <div className="grow">
                    <p className="strong"><TimeText iso={copy.modified} /></p>
                    <p className="small soft">{formatBytes(copy.size)} <span className="code">{copy.key}</span></p>
                  </div>
                  {copy.checked === true && <Tag kind="ok">Checked</Tag>}
                  {copy.checked === false && <Tag kind="bad">Could not be read</Tag>}
                  <a className="btn btn-icon btn-plain" aria-label={`Download ${copy.key}`} href={`/api/projects/${slug}/backups/${encodeURIComponent(copy.key)}/download`}><Icon name="download" /></a>
                  <Button onClick={() => { setSaveCopy(true); setRestoreKey(copy.key) }}>Restore<span className="sr"> {copy.key}</span></Button>
                </li>
              ))}
            </ul>
          )}
        </section>
        <Panel title="Automatic backups">
          <Field label="How often">
            <select className="select" id="sched" value={interval} onChange={(event) => setInterval(event.target.value)}>
              {settings.data?.interval === "custom" && <option value="custom">Current custom schedule</option>}
              {intervals.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
            </select>
          </Field>
          <Field label="Copies to keep" hint="This counts automatic copies only. 0 keeps every one.">
            <input className="input" type="number" min={0} max={100} value={keep} onChange={(event) => setKeep(Number(event.target.value))} />
          </Field>
          <Button onClick={() => save.mutate()} disabled={save.isPending}>Save schedule</Button>
          {chosen && <p className="small soft">{chosen.detail}</p>}
        </Panel>
      </div>
      {restoreKey && (
        <Dialog title="Restore this copy?" confirm={restore.isPending ? "Restoring copy" : "Restore copy"} danger match={slug} busy={restore.isPending} onClose={() => setRestoreKey("")} onConfirm={() => restore.mutate(restoreKey)}>
          <p>{slug} will go back to this copy. Anything saved since then will be replaced.</p>
          <label className="check"><input type="checkbox" checked={saveCopy} onChange={(event) => setSaveCopy(event.target.checked)} /><span><span className="strong">Save a copy first</span><br /><span className="small soft">You can restore it from Backups if something goes wrong.</span></span></label>
          <ErrorNote error={restore.error} />
        </Dialog>
      )}
      {upload && <UploadDialog slug={slug} onClose={closeUpload} />}
    </div>
  )
}

function UploadDialog({ slug, onClose }: { slug: string; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [file, setFile] = useState<File | null>(null)
  const [error, setError] = useState("")
  const [progress, setProgress] = useState(0)
  const upload = useMutation({
    mutationFn: () => new Promise<void>((resolve, reject) => {
      if (!file) {
        reject(new Error("Choose a zip file."))
        return
      }
      const xhr = new XMLHttpRequest()
      xhr.open("POST", `/api/projects/${slug}/backups/upload?name=${encodeURIComponent(file.name)}`)
      xhr.setRequestHeader("X-MyOpenBase-Request", "1")
      xhr.withCredentials = true
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable) setProgress(Math.round((event.loaded / event.total) * 100))
      }
      xhr.onload = () => {
        const data = JSON.parse(xhr.responseText || "{}") as { error?: string }
        if (xhr.status >= 200 && xhr.status < 300) resolve()
        else reject(new Error(data.error || "The upload failed."))
      }
      xhr.onerror = () => reject(new Error("The upload failed."))
      xhr.send(file)
    }),
    onSuccess: async () => { toast("Copy uploaded"); await qc.invalidateQueries({ queryKey: ["backups", slug] }); onClose() },
    onError: (err) => setError(err instanceof Error ? err.message : "The upload failed."),
  })
  const label = upload.isPending ? `Uploading ${progress}%` : "Upload"
  return (
    <Dialog title="Upload a copy" confirm={label} busy={upload.isPending} disabled={!file} onClose={onClose} onConfirm={() => upload.mutate()}>
      <Field label="Zip file" hint="A PocketBase backup zip. It is stored with the other copies of this project.">
        <input className="input" type="file" accept=".zip,application/zip" onChange={(event) => setFile(event.target.files?.[0] || null)} />
      </Field>
      {error && <p className="error" role="alert">{error}</p>}
    </Dialog>
  )
}
