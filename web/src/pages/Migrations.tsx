import { useEffect, useMemo, useState } from "react"
import { useParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import CodeMirror from "@uiw/react-codemirror"
import { javascript } from "@codemirror/lang-javascript"
import { EditorView } from "@codemirror/view"
import { api } from "../api"
import { migrationTitle } from "../text"
import { Button, Dialog, ErrorNote, Field, Icon, Skeleton, Tag, useShowSkeleton, useToast } from "../components/ui"

type Item = { name: string; applied: boolean; body?: string }

const editorTheme = EditorView.theme({
  "&": { background: "transparent", color: "var(--ink)" },
  ".cm-content": { fontFamily: "var(--font-mono)", fontSize: "1rem" },
  ".cm-gutters": { background: "transparent", color: "var(--ink-soft)", border: "none" },
  ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: "var(--denim-wash)" },
})

export function MigrationsPage() {
  const { slug = "" } = useParams()
  const qc = useQueryClient()
  const toast = useToast()
  const list = useQuery({ queryKey: ["migrations", slug], queryFn: () => api<Item[]>(`/api/projects/${slug}/migrations`) })
  const [selected, setSelected] = useState("")
  const [body, setBody] = useState("")
  const [creating, setCreating] = useState(false)
  const [review, setReview] = useState(false)
  const [rollback, setRollback] = useState(false)
  const [saveCopy, setSaveCopy] = useState(true)
  const extensions = useMemo(() => [javascript(), editorTheme], [])
  const items = list.data || []
  const pending = items.filter((item) => !item.applied)
  const newestApplied = [...items].reverse().find((item) => item.applied)
  const current = items.find((item) => item.name === selected) || items[0]
  const skeleton = useShowSkeleton(list.isLoading)
  useEffect(() => {
    if (!selected && items[0]) setSelected(items[0].name)
  }, [items, selected])
  const detail = useQuery({
    queryKey: ["migration", slug, current?.name],
    enabled: !!current,
    queryFn: () => api<Item>(`/api/projects/${slug}/migrations/${current.name}`),
  })
  useEffect(() => { if (detail.data) setBody(detail.data.body || "") }, [detail.data])
  const save = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/migrations/${current.name}`, { method: "PUT", body: JSON.stringify({ body }) }),
    onSuccess: () => toast("Migration saved"),
  })
  const apply = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/migrations/apply`, { method: "POST", body: JSON.stringify({ saveCopy }) }),
    onSuccess: async () => { toast("Migration applied"); setReview(false); await qc.invalidateQueries({ queryKey: ["migrations", slug] }) },
  })
  const undo = useMutation({
    mutationFn: () => api(`/api/projects/${slug}/migrations/rollback`, { method: "POST", body: JSON.stringify({ saveCopy }) }),
    onSuccess: async () => { toast("Migration rolled back"); setRollback(false); await qc.invalidateQueries({ queryKey: ["migrations", slug] }) },
  })
  if (skeleton) return <Skeleton />
  if (list.isLoading) return null
  if (list.isError) return <ErrorNote error={list.error} />
  const add = <Button kind={pending.length ? "" : "primary"} icon="plus" onClick={() => setCreating(true)}>New migration</Button>
  const applyButton = pending.length > 0 ? <Button kind="primary" icon="play" onClick={() => { setSaveCopy(true); setReview(true) }}>Review and apply {pending.length}</Button> : null
  if (!items.length) {
    return (
      <div>
        <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>Migrations</h1><p className="soft measure">Changes to the structure of this database, kept as files.</p></div></header>
        <div className="empty"><Icon name="migrations" /><h2>No migrations yet</h2><p className="soft measure">Add a JavaScript file that creates or changes a table. You can review it before it runs.</p>{add}</div>
        {creating && <NewMigration slug={slug} onClose={() => setCreating(false)} onCreated={setSelected} />}
      </div>
    )
  }
  return (
    <div>
      <header className="head">
        <div className="stack-sm"><h1 tabIndex={-1}>Migrations</h1><p className="soft measure">{pending.length ? `${pending.length} change is waiting. It has not touched the database yet.` : "Everything is applied."}</p></div>
        <div className="row">{add}{applyButton}</div>
      </header>
      <div className="split split-wide">
        <nav className="stack-sm" aria-label="Migration files">
          {items.map((item) => (
            <button key={item.name} type="button" className="pick code" aria-current={item.name === current?.name} onClick={() => setSelected(item.name)}>
              <span className="grow"><span className="strong" style={{ display: "block" }}>{migrationTitle(item.name)}</span>{item.name}</span>
              <Tag kind={item.applied ? "ok" : "wait"}>{item.applied ? "Applied" : "Pending"}</Tag>
            </button>
          ))}
        </nav>
        {current && (
          <section className="stack">
            <div className="row between">
              <h2>{migrationTitle(current.name)}</h2>
              <span className="small soft code">{current.name}</span>
            </div>
            <p className="small soft">{current.applied ? "Applied files cannot be edited after they run." : "You can still edit this file."}</p>
            <div className="editor">
              <CodeMirror value={body} height="280px" theme="none" extensions={extensions} editable={!current.applied} onChange={setBody} basicSetup={{ lineNumbers: false }} />
              {!current.applied && <div className="editor-bar"><Button onClick={() => save.mutate()} disabled={save.isPending}>Save file</Button></div>}
            </div>
            <ErrorNote error={save.error} />
            {newestApplied?.name === current.name && <div><Button icon="undo" onClick={() => { setSaveCopy(true); setRollback(true) }}>Roll back this migration</Button></div>}
          </section>
        )}
      </div>
      {creating && <NewMigration slug={slug} onClose={() => setCreating(false)} onCreated={setSelected} />}
      {review && (
        <Dialog title={`Apply ${pending.length} migration to ${slug}?`} confirm={apply.isPending ? "Applying migration" : "Apply migration"} busy={apply.isPending} onClose={() => setReview(false)} onConfirm={() => apply.mutate()}>
          {pending.map((item) => <div key={item.name} className="stack-sm"><p className="strong">{migrationTitle(item.name)}</p><p className="code small">{item.name}</p><pre className="codebox">{item.body || body}</pre></div>)}
          <label className="check"><input type="checkbox" checked={saveCopy} onChange={(event) => setSaveCopy(event.target.checked)} /><span><span className="strong">Save a copy first</span><br /><span className="small soft">You can restore it from Backups if something goes wrong.</span></span></label>
          <ErrorNote error={apply.error} />
        </Dialog>
      )}
      {rollback && newestApplied && (
        <Dialog title={`Roll back ${migrationTitle(newestApplied.name)}?`} confirm={undo.isPending ? "Rolling back" : "Roll back"} danger busy={undo.isPending} onClose={() => setRollback(false)} onConfirm={() => undo.mutate()}>
          <p>This undoes the newest applied file, <span className="code">{newestApplied.name}</span>, and can remove data stored by that change.</p>
          <label className="check"><input type="checkbox" checked={saveCopy} onChange={(event) => setSaveCopy(event.target.checked)} /><span><span className="strong">Save a copy first</span><br /><span className="small soft">You can restore it from Backups if something goes wrong.</span></span></label>
          <ErrorNote error={undo.error} />
        </Dialog>
      )}
    </div>
  )
}

function NewMigration({ slug, onClose, onCreated }: { slug: string; onClose: () => void; onCreated: (name: string) => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [title, setTitle] = useState("")
  const [kind, setKind] = useState("collection")
  const create = useMutation({
    mutationFn: () => api<Item>(`/api/projects/${slug}/migrations`, { method: "POST", body: JSON.stringify({ title, kind }) }),
    onSuccess: async (item) => {
      toast("Migration added")
      onCreated(item.name)
      await qc.invalidateQueries({ queryKey: ["migrations", slug] })
      onClose()
    },
  })
  return (
    <Dialog title="New migration" confirm="Add migration" onClose={onClose} onConfirm={() => create.mutate()}>
      <Field label="What does it change?"><input className="input" value={title} placeholder="add servings" autoComplete="off" onChange={(event) => setTitle(event.target.value)} /></Field>
      <Field label="Kind">
        <select className="select" value={kind} onChange={(event) => setKind(event.target.value)}>
          <option value="collection">Collection</option>
          <option value="field">Field</option>
          <option value="sql">SQL</option>
        </select>
      </Field>
      <p className="small soft">This only adds the JavaScript file. You will review it before it runs.</p>
      <ErrorNote error={create.error} />
    </Dialog>
  )
}
