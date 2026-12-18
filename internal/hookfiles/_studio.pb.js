/// <reference path="../pb_data/types.d.ts" />

routerAdd("POST", "/api/_studio/sql/exec", (e) => {
  const expected = $os.getenv("MYOPENBASE_HOOK_SECRET")
  const got = e.request.header.get("X-Studio-Secret")
  if (!expected || got !== expected) {
    throw new ForbiddenError("Rejected studio request.")
  }

  const info = e.requestInfo()
  const body = (info && info.body) || {}
  const statements = body.statements
  const dryRun = !!body.dryRun
  if (!Array.isArray(statements) || statements.length === 0) {
    throw new BadRequestError("No statements.")
  }
  if (statements.length > 50) {
    throw new BadRequestError("Too many statements.")
  }

  const results = []
  e.app.runInTransaction((txApp) => {
    const db = txApp.db()
    if (dryRun) {
      db.newQuery("SAVEPOINT myopenbase_dry").execute()
    }
    try {
      for (let i = 0; i < statements.length; i++) {
        const sql = String(statements[i] || "").trim()
        if (!sql) {
          throw new BadRequestError("Empty statement.")
        }
        const res = db.newQuery(sql).execute()
        let n = 0
        try {
          n = res.rowsAffected()
        } catch (_) {
          n = 0
        }
        results.push({ index: i, rowsAffected: n })
      }
      if (dryRun) {
        db.newQuery("ROLLBACK TO myopenbase_dry").execute()
        db.newQuery("RELEASE myopenbase_dry").execute()
      }
    } catch (err) {
      if (dryRun) {
        try { db.newQuery("ROLLBACK TO myopenbase_dry").execute() } catch (_) {}
        try { db.newQuery("RELEASE myopenbase_dry").execute() } catch (_) {}
      }
      const msg = String(err && err.value !== undefined ? err.value : err)
      throw new BadRequestError(msg)
    }
  })

  return e.json(200, { dryRun: dryRun, rolledBack: dryRun, results: results })
}, $apis.requireSuperuserAuth())
