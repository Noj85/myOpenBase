export function saidTime(iso: string, now = new Date()) {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const time = date.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  const day = new Date(date)
  day.setHours(0, 0, 0, 0)
  const diff = Math.round((start.getTime() - day.getTime()) / 86400000)
  if (diff === 0) return `Today, ${time}`
  if (diff === 1) return `Yesterday, ${time}`
  const month = date.toLocaleDateString(undefined, { month: "short", day: "numeric" })
  if (date.getFullYear() !== now.getFullYear()) return `${month}, ${date.getFullYear()}, ${time}`
  return `${month}, ${time}`
}

export function dayGroup(iso: string, now = new Date()) {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return "Earlier"
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  const day = new Date(date)
  day.setHours(0, 0, 0, 0)
  const diff = Math.round((start.getTime() - day.getTime()) / 86400000)
  if (diff === 0) return "Today"
  if (diff === 1) return "Yesterday"
  return date.toLocaleDateString(undefined, { month: "long", day: "numeric", year: date.getFullYear() === now.getFullYear() ? undefined : "numeric" })
}

export function activitySentence(action: string, slug: string, detail: string) {
  const name = slug || "a project"
  switch (action) {
    case "project.create": return `You created ${name}`
    case "project.start": return `You started ${name}`
    case "project.stop": return `You stopped ${name}`
    case "project.restart": return `You restarted ${name}`
    case "project.delete": return `You deleted ${name}`
    case "project.clone": return `You cloned ${name}`
    case "project.upgrade": return `You changed the PocketBase version for ${name}`
    case "auth.login": return "You signed in"
    case "auth.login.failed": return "A sign-in failed"
    case "auth.setup": return "You set up this panel"
    case "auth.password": return "You changed your password"
    case "migration.apply": return `You applied a migration on ${name}`
    case "migration.rollback": return `You rolled back a migration on ${name}`
    default:
      return detail || action.replaceAll(".", " ")
  }
}

export type LogView = { time: string; level: string; message: string; raw: string }

export function parseLog(text: string, at = "", stream = ""): LogView {
  const raw = text
  const stamped = text.match(/^(?:\d{4}\/\d{2}\/\d{2}\s+)?(\d{2}:\d{2}:\d{2})\s+(INFO|ERROR|WARN|DEBUG)\s+([\s\S]*)$/i)
  const clock = at ? new Date(at).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }) : ""
  if (/server started/i.test(raw)) {
    return { time: stamped?.[1] || clock, level: "Info", message: "Started and ready for apps", raw }
  }
  if (!stamped) {
    const level = stream === "stderr" ? "Error" : "Info"
    return { time: clock, level, message: raw, raw }
  }
  const word = stamped[2].toLowerCase()
  const level = word === "error" ? "Error" : word === "warn" ? "Warning" : "Info"
  return { time: stamped[1], level, message: stamped[3], raw }
}

export function migrationTitle(name: string) {
  const words = name.replace(/\.js$/, "").replace(/^\d+_/, "").replaceAll("_", " ").trim()
  if (!words) return name
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export function envLabel(env: string) {
  if (env === "prod") return "Production"
  if (env === "staging") return "Staging"
  return "Development"
}
