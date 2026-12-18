import { useEffect, useMemo, useRef, useState } from "react"
import { useParams } from "react-router-dom"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import CodeMirror from "@uiw/react-codemirror"
import { sql, SQLite } from "@codemirror/lang-sql"
import { EditorView, keymap } from "@codemirror/view"
import { api, download } from "../api"
import { Button, Dialog, ErrorNote, Field, Icon, Note, Skeleton, Switch, useShowSkeleton, useToast } from "../components/ui"

type Schema = { database: string; tables: { name: string; system: boolean; columns: { name: string }[] }[] }
type Result = { columns: string[]; rows: unknown[][]; durationMs: number; truncated: boolean }
type Exec = { dryRun: boolean; rolledBack: boolean; warnings?: string[]; results: { index: number; rowsAffected: number }[] }

const editorTheme = EditorView.theme({
  "&": { background: "transparent", color: "var(--ink)" },
  ".cm-content": { fontFamily: "var(--font-mono)", fontSize: "1rem" },
  ".cm-gutters": { background: "transparent", color: "var(--ink-soft)", border: "none" },
  ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: "var(--denim-wash)" },
})

export function SqlPage() {
  const { slug = "" } = useParams()
  const qc = useQueryClient()
  const toast = useToast()
  const [tab, setTab] = useState("Tables")
  const [database, setDatabase] = useState("data")
  const [script, setScript] = useState("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
  const [write, setWrite] = useState(false)
  const [saveOpen, setSaveOpen] = useState(false)
  const [saveName, setSaveName] = useState("")
  useEffect(() => () => setWrite(false), [slug])
  const [preview, setPreview] = useState<Exec | null>(null)
  const [result, setResult] = useState<Result | null>(null)
  const schema = useQuery({ queryKey: ["schema", slug, database], queryFn: () => api<Schema>(`/api/projects/${slug}/schema?database=${database}`) })
  const history = useQuery({ queryKey: ["history", slug], queryFn: () => api<{ id: number; sql: string; ok: boolean }[]>(`/api/projects/${slug}/sql/history`) })
  const saved = useQuery({ queryKey: ["saved", slug], queryFn: () => api<{ id: string; name: string; sql: string; database: string }[]>(`/api/projects/${slug}/sql/saved`) })
  const skeleton = useShowSkeleton(schema.isLoading && !schema.data)
  const schemaMap = useMemo(() => {
    const map: Record<string, string[]> = {}
    for (const table of schema.data?.tables || []) map[table.name] = table.columns.map((column) => column.name)
    return map
  }, [schema.data])
  const runRef = useRef<() => void>(() => {})
  const extensions = useMemo(() => [sql({ dialect: SQLite, schema: schemaMap }), editorTheme, keymap.of([{ key: "Mod-Enter", run: () => { runRef.current(); return true } }])], [schemaMap])
  const query = useMutation({
    mutationFn: () => api<Result>(`/api/projects/${slug}/sql`, { method: "POST", body: JSON.stringify({ sql: script, database }) }),
    onSuccess: (data) => { setResult(data); setPreview(null); void qc.invalidateQueries({ queryKey: ["history", slug] }) },
  })
  const exec = useMutation({
    mutationFn: (commit: boolean) => api<Exec>(`/api/projects/${slug}/sql/exec`, { method: "POST", body: JSON.stringify({ sql: script, commit, saveCopy: true }) }),
    onSuccess: (data, commit) => {
      setPreview(data)
      setResult(null)
      if (commit) { toast("Change saved"); void qc.invalidateQueries({ queryKey: ["schema", slug] }) }
      void qc.invalidateQueries({ queryKey: ["history", slug] })
    },
  })
  runRef.current = () => { if (write) exec.mutate(false); else query.mutate() }
  const run = () => {
    if (!write) { query.mutate(); return }
    if (preview?.dryRun) exec.mutate(true)
    else exec.mutate(false)
  }
  runRef.current = run
  const save = useMutation({
    mutationFn: (name: string) => api(`/api/projects/${slug}/sql/saved`, { method: "POST", body: JSON.stringify({ name, sql: script, database }) }),
    onSuccess: async () => { toast("Query saved"); setSaveOpen(false); setSaveName(""); await qc.invalidateQueries({ queryKey: ["saved", slug] }) },
  })
  const mine = schema.data?.tables.filter((table) => !table.system) || []
  const system = schema.data?.tables.filter((table) => table.system) || []
  return (
    <div className="stack-lg">
      <header className="head"><div className="stack-sm"><h1 tabIndex={-1}>SQL</h1><p className="soft measure">Look at your rows. Nothing changes unless you turn on write mode.</p></div></header>
      {skeleton && <Skeleton />}
      <div className="split">
        <div className="stack">
          <div className="tabs" role="group" aria-label="Show">
            {["Tables", "Saved", "History"].map((item) => <button key={item} type="button" aria-pressed={tab === item} onClick={() => setTab(item)}>{item}</button>)}
          </div>
          {tab === "Tables" && (
            <div>
              <Field label="Database">
                <select className="select" value={database} onChange={(event) => { setDatabase(event.target.value); setWrite(false) }}>
                  <option value="data">Application</option>
                  <option value="logs">Logs</option>
                </select>
              </Field>
              {mine.map((table) => <button key={table.name} type="button" className="pick code" onClick={() => setScript(`SELECT * FROM "${table.name.replaceAll('"', '""')}" LIMIT 20`)}><Icon name="table" />{table.name}</button>)}
              <details><summary><Icon name="right" className="icon-sm" />System tables</summary>{system.map((table) => <button key={table.name} type="button" className="pick code" onClick={() => setScript(`SELECT * FROM "${table.name.replaceAll('"', '""')}" LIMIT 20`)}>{table.name}</button>)}</details>
            </div>
          )}
          {tab === "Saved" && ((saved.data || []).length === 0 ? <p className="soft" style={{ padding: "8px 12px" }}>Nothing saved yet. Save a query to keep it here.</p> : saved.data?.map((item) => (
            <button key={item.id} type="button" className="pick code" onClick={() => { setScript(item.sql); setDatabase(item.database === "logs" ? "logs" : "data") }}>{item.name}</button>
          )))}
          {tab === "History" && ((history.data || []).length === 0 ? <p className="soft" style={{ padding: "8px 12px" }}>Queries you run will show up here.</p> : history.data?.slice(0, 20).map((item) => (
            <button key={item.id} type="button" className="pick code" onClick={() => setScript(item.sql)}>{item.sql.split("\n")[0]}</button>
          )))}
        </div>
        <div className="stack" style={{ gap: 24 }}>
          <div className="editor" data-write={write}>
            <label className="sr" htmlFor="sql">SQL statement</label>
            <CodeMirror id="sql" value={script} height="180px" theme="none" extensions={extensions} onChange={(value) => { setScript(value); setPreview(null) }} basicSetup={{ lineNumbers: false }} />
            <div className="editor-bar">
              <Button kind="primary" icon={write ? "pencil" : "play"} disabled={query.isPending || exec.isPending} onClick={run}>{write ? (preview?.dryRun ? "Commit change" : "Run and change data") : "Run"}</Button>
              <span className="kbd desktop-only">⌘ Enter</span>
              <Button kind="plain" icon="save" onClick={() => setSaveOpen(true)}>Save query</Button>
              <Switch checked={write} onChange={(value) => { setWrite(value); setPreview(null) }}>Write mode</Switch>
            </div>
          </div>
          {write && <Note kind="caution" icon="pencil"><p className="strong">Write mode is on.</p><p>The first run previews the change. Commit saves it, after a copy of {slug}. Write mode turns off when you leave this page.</p></Note>}
          <ErrorNote error={query.error || exec.error || save.error} />
          {query.error && <pre className="codebox">{query.error instanceof Error ? query.error.message : ""}</pre>}
          {preview?.warnings?.map((warning) => <p key={warning} className="soft">{warning}</p>)}
          {preview && <p>{preview.dryRun ? "Preview rolled back. Commit change to keep it." : "Committed."} {preview.results.map((row) => `${row.rowsAffected} rows`).join(", ")}</p>}
          {result && (
            <section className="stack">
              <div className="row between"><h2>{result.rows.length} rows</h2><span className="small soft">Took {result.durationMs} ms{result.truncated ? ". Truncated." : ""}</span></div>
              <div className="row">
                <Button kind="plain" onClick={() => download("result.json", JSON.stringify(result.rows), "application/json")}>JSON</Button>
                <Button kind="plain" onClick={() => download("result.csv", toCSV(result), "text/csv")}>CSV</Button>
              </div>
              <div className="table-wrap" tabIndex={0} role="region" aria-label="Results">
                <table>
                  <thead><tr>{result.columns.map((column) => <th key={column}>{column}</th>)}</tr></thead>
                  <tbody>{result.rows.map((row, index) => <tr key={index}>{row.map((cell, cellIndex) => <td key={cellIndex}>{cell === null || cell === undefined ? "null" : String(cell)}</td>)}</tr>)}</tbody>
                </table>
              </div>
            </section>
          )}
          {!result && !preview && <p className="soft">Results will appear here. Choose a table to start with its first 20 rows.</p>}
        </div>
      </div>
      {saveOpen && (
        <Dialog title="Save query" confirm={save.isPending ? "Saving query" : "Save query"} busy={save.isPending} disabled={!saveName.trim()} onClose={() => setSaveOpen(false)} onConfirm={() => save.mutate(saveName.trim())}>
          <Field label="Name"><input className="input" value={saveName} autoFocus onChange={(event) => setSaveName(event.target.value)} /></Field>
          <ErrorNote error={save.error} />
        </Dialog>
      )}
    </div>
  )
}

function toCSV(result: Result) {
  const esc = (value: unknown) => `"${String(value ?? "").replaceAll('"', '""')}"`
  return [result.columns.map(esc).join(","), ...result.rows.map((row) => row.map(esc).join(","))].join("\n")
}
