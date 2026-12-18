import { cloneElement, createContext, isValidElement, useContext, useEffect, useId, useRef, useState, type ButtonHTMLAttributes, type ReactElement, type ReactNode } from "react"
import { ICONS } from "../icons"
import { saidTime } from "../text"

export const COLORS = ["blue", "moss", "rust", "plum", "ochre", "teal"] as const

export function Icon({ name, className = "" }: { name: string; className?: string }) {
  return <svg className={`icon ${className}`} viewBox="0 0 24 24" aria-hidden="true" dangerouslySetInnerHTML={{ __html: ICONS[name] || "" }} />
}

export function Mark() {
  return (
    <svg viewBox="0 0 64 64" width="64" height="64" aria-hidden="true">
      <rect x="11" y="4" width="13" height="32" rx="3.5" fill="var(--stitch)" />
      <rect x="25.5" y="15.5" width="13" height="20" rx="3.5" fill="var(--pocket-blue)" />
      <rect x="40" y="10" width="13" height="26" rx="3.5" fill="var(--pocket-teal)" />
      <path fill="var(--denim)" d="M6 28a4 4 0 0 1 4-4h44a4 4 0 0 1 4 4v12c0 13-11 20-26 20S6 53 6 40z" />
      <path fill="none" stroke="var(--on-denim)" strokeWidth="2.2" strokeLinecap="round" strokeDasharray="4.2 4.4" d="M12.5 31v9c0 9.3 8 13.8 19.5 13.8S51.5 49.3 51.5 40v-9" />
    </svg>
  )
}

export function Glyph({ color, on = true }: { color: string; on?: boolean }) {
  return (
    <svg className="glyph" viewBox="0 0 64 64" aria-hidden="true">
      <rect x="12" y={on ? 5 : 15} width="22" height="30" rx="6" fill={`var(--pocket-${color})`} opacity={on ? 1 : 0.55} />
      <path fill={`var(--pocket-${color})`} d="M6 30a5 5 0 0 1 5-5h42a5 5 0 0 1 5 5v10c0 13-11 20-26 20S6 53 6 40z" />
      <path d="M8 25h48" stroke="var(--surface)" strokeWidth="3" />
    </svg>
  )
}

const ToastContext = createContext<(message: string) => void>(() => {})

export function ToastProvider({ children }: { children: ReactNode }) {
  const [message, setMessage] = useState("")
  const timer = useRef(0)
  const push = (next: string) => {
    setMessage(next)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setMessage(""), 2600)
  }
  return (
    <ToastContext.Provider value={push}>
      {children}
      <div className={message ? "toast on" : "toast"} role="status">{message}</div>
    </ToastContext.Provider>
  )
}

export function useToast() {
  return useContext(ToastContext)
}

export async function copyText(text: string, toast: (message: string) => void) {
  try {
    await navigator.clipboard.writeText(text)
    toast("Copied")
  } catch {
    toast("Copying is blocked here. Select the text instead.")
  }
}

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & { kind?: "" | "primary" | "danger" | "plain" | "icon"; block?: boolean; icon?: string }

export function Button({ kind = "", block, icon, className = "", children, type = "button", ...props }: ButtonProps) {
  const cls = ["btn", kind ? `btn-${kind}` : "", block ? "btn-block" : "", className].filter(Boolean).join(" ")
  return <button type={type} className={cls} {...props}>{icon && <Icon name={icon} />}{children}</button>
}

export function Status({ status }: { status: "running" | "stopped" | "problem" | "starting" }) {
  const word = status === "running" ? "Running" : status === "problem" ? "Needs attention" : status === "starting" ? "Starting" : "Stopped"
  return <span className={`status status-${status}`}><Icon name={`status-${status}`} />{word}</span>
}

export function Tag({ kind = "", children }: { kind?: "" | "ok" | "wait" | "bad"; children: ReactNode }) {
  return <span className={kind ? `tag tag-${kind}` : "tag"}>{children}</span>
}

export function Note({ kind = "", icon, children }: { kind?: "" | "caution" | "danger" | "ok"; icon: string; children: ReactNode }) {
  return <div className={kind ? `note note-${kind}` : "note"}><Icon name={icon} /><div>{children}</div></div>
}

export function Field({ label, hint, error, children }: { label: string; hint?: string; error?: string; children: ReactNode }) {
  const id = useId()
  const control = isValidElement(children) ? cloneElement(children as ReactElement<{ id?: string }>, { id }) : children
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {control}
      {hint && <p className="small soft">{hint}</p>}
      {error && <p className="error" role="alert">{error}</p>}
    </div>
  )
}

export function Switch({ checked, onChange, children }: { checked: boolean; onChange: (value: boolean) => void; children: ReactNode }) {
  return <button type="button" className="switch" role="switch" aria-checked={checked} onClick={() => onChange(!checked)}><i />{children}</button>
}

export function Panel({ danger, title, children }: { danger?: boolean; title?: string; children: ReactNode }) {
  return <section className={danger ? "panel panel-danger stack" : "panel stack"}>{title && <h2>{title}</h2>}{children}</section>
}

export function TimeText({ iso }: { iso: string }) {
  const exact = new Date(iso)
  const title = Number.isNaN(exact.getTime()) ? iso : exact.toISOString()
  return <time dateTime={title} title={title}>{saidTime(iso)}</time>
}

export function useShowSkeleton(loading: boolean) {
  const [show, setShow] = useState(false)
  useEffect(() => {
    if (!loading) {
      setShow(false)
      return
    }
    const timer = window.setTimeout(() => setShow(true), 300)
    return () => window.clearTimeout(timer)
  }, [loading])
  return loading && show
}

export function Skeleton() {
  return <div className="stack" aria-hidden="true"><span className="skeleton" style={{ height: 32, width: "46%" }} /><span className="skeleton" style={{ height: 160 }} /><span className="skeleton" style={{ height: 88 }} /></div>
}

export function ErrorNote({ error }: { error: unknown }) {
  if (!error) return null
  const message = error instanceof Error ? error.message : "Something went wrong."
  return <Note kind="danger" icon="warning"><p className="strong">{message}</p><p>Try again. What you typed is still here.</p></Note>
}

export function Dialog({ title, children, confirm, danger, match, busy, disabled, onClose, onConfirm }: { title: string; children: ReactNode; confirm: string; danger?: boolean; match?: string; busy?: boolean; disabled?: boolean; onClose: () => void; onConfirm: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  const opener = useRef<HTMLElement | null>(null)
  const [typed, setTyped] = useState("")
  useEffect(() => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
    ref.current?.showModal()
    return () => opener.current?.focus()
  }, [])
  return (
    <dialog ref={ref} aria-labelledby="dt" onClose={onClose} onCancel={(event) => { event.preventDefault(); onClose() }}>
      <form method="dialog" onSubmit={(event) => { event.preventDefault(); if (busy || disabled || (match !== undefined && typed !== match)) return; onConfirm() }}>
        <h2 id="dt">{title}</h2>
        {children}
        {match !== undefined && (
          <Field label={`Type ${match} to confirm`}>
            <input className="input code" autoComplete="off" spellCheck={false} value={typed} onChange={(event) => setTyped(event.target.value)} />
          </Field>
        )}
        <div className="dialog-end">
          <Button onClick={onClose}>Cancel</Button>
          <Button kind={danger ? "danger" : "primary"} type="submit" disabled={!!busy || !!disabled || (match !== undefined && typed !== match)}>{confirm}</Button>
        </div>
      </form>
    </dialog>
  )
}
