import { describe, expect, it } from "vitest"
import { activitySentence, parseLog, saidTime } from "./text"

describe("saidTime", () => {
  const now = new Date(2026, 11, 15, 18, 0, 0)
  it("says today and yesterday the way people do", () => {
    const today = new Date(2026, 11, 15, 8, 11, 0)
    const yesterday = new Date(2026, 11, 14, 15, 0, 0)
    expect(saidTime(today.toISOString(), now)).toMatch(/^Today, /)
    expect(saidTime(yesterday.toISOString(), now)).toMatch(/^Yesterday, /)
  })
})

describe("activitySentence", () => {
  it("turns known events into sentences and keeps the raw action available", () => {
    expect(activitySentence("project.create", "habits", "")).toBe("You created habits")
    expect(activitySentence("auth.login", "", "")).toBe("You signed in")
    expect(activitySentence("custom.event", "habits", "PocketBase printed this")).toBe("PocketBase printed this")
  })
})

describe("parseLog", () => {
  it("maps a known start line and leaves unknown lines unchanged", () => {
    const known = parseLog("2026/12/15 12:36:06 INFO Server started at http://127.0.0.1:19000")
    expect(known.time).toBe("12:36:06")
    expect(known.level).toBe("Info")
    expect(known.message).toBe("Started and ready for apps")
    expect(known.raw).toContain("Server started")
    const odd = parseLog("not a pocketbase line", "", "stdout")
    expect(odd.message).toBe("not a pocketbase line")
    expect(odd.raw).toBe(odd.message)
  })
})
