let unauthorized: (() => void) | null = null

export function onUnauthorized(fn: () => void) {
  unauthorized = fn
}

export class ApiError extends Error {
  status: number
  output?: string
  code?: string
  constructor(status: number, message: string, extra?: { output?: string; code?: string }) {
    super(message)
    this.status = status
    this.output = extra?.output
    this.code = extra?.code
  }
}

export async function api<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers = new Headers(opts.headers)
  if (opts.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json")
  headers.set("X-MyOpenBase-Request", "1")
  const res = await fetch(path, { ...opts, headers, credentials: "same-origin" })
  const text = await res.text()
  const data = text ? JSON.parse(text) as Record<string, unknown> : {}
  if (!res.ok) {
    if (res.status === 401 && path !== "/api/login" && data.code !== "totp_required") unauthorized?.()
    throw new ApiError(res.status, String(data.error || res.statusText), {
      output: typeof data.output === "string" ? data.output : undefined,
      code: typeof data.code === "string" ? data.code : undefined,
    })
  }
  return data as T
}

export type Project = {
  slug: string
  name: string
  environment: "dev" | "staging" | "prod"
  version: string
  port: number
  status: "running" | "starting" | "stopped" | "failed"
  url: string
  dashboardUrl: string
  superuserEmail: string
  automigrate: boolean
  diskBytes: number
  createdAt: string
  uptimeSeconds: number
  lastError?: string
  healthy: boolean
  pid?: number
  testedVersion: boolean
  color: string
  lastBackupAt?: string
  backupOverdue: boolean
  problem: boolean
  pendingMigrations: number
}

export type SetupStatus = {
  needsSetup: boolean
  dev: boolean
  domain: string
  studioURL: string
  version: string
}

export function formatBytes(n: number) {
  if (!n) return "0 B"
  const units = ["B", "KB", "MB", "GB"]
  let value = n
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value >= 10 || i === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[i]}`
}

export function formatUptime(seconds: number) {
  if (!seconds) return "Just started"
  if (seconds < 60) return `${seconds}s`
  const m = Math.floor(seconds / 60)
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  return `${h}h ${m % 60}m`
}

export async function downloadProjectBackup(slug: string) {
  const data = await api<{ key: string }>(`/api/projects/${slug}/backups`, { method: "POST", body: "{}" })
  const link = document.createElement("a")
  link.href = `/api/projects/${slug}/backups/${encodeURIComponent(data.key)}/download`
  link.download = data.key
  document.body.appendChild(link)
  link.click()
  link.remove()
  return data
}

export function slugify(name: string) {
  return name.toLowerCase().trim().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40)
}

export function download(filename: string, contents: string, type: string) {
  const blob = new Blob([contents], { type })
  const url = URL.createObjectURL(blob)
  const a = document.createElement("a")
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}
