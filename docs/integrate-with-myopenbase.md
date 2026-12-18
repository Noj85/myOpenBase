# Integrate an existing PocketBase app with myOpenBase

Read this before changing the app. myOpenBase is a manager for many PocketBase databases on one machine. It is not a new database API. The app keeps using the official PocketBase client and the normal `/api/` routes. Only the base URL changes. The manager's own address still uses the host `studio.<domain>`.

## The rule

The app talks to one project URL. It never talks to the studio, and it never calls `/api/_studio/`.

| What | Local URL right now | Production shape |
| --- | --- | --- |
| myOpenBase (humans only) | `http://studio.localhost:8090` | `https://studio.<domain>` |
| One database | `http://<slug>.localhost:8090` | `https://<slug>.<domain>` |
| That database's admin UI | `http://<slug>.localhost:8090/_/` | `https://<slug>.<domain>/_/` |
| Health | `http://<slug>.localhost:8090/api/health` | `https://<slug>.<domain>/api/health` |

`127.0.0.1:8090` and `localhost:8090` are the studio, not a PocketBase. If this app currently uses `http://127.0.0.1:8090` as its PocketBase, that address is wrong after moving here. Replace it with the project URL from the Connect page.

`*.localhost` resolves to this machine. No hosts-file edit is required for local development.

## What the human must do first

1. Open `http://studio.localhost:8090` and sign in. Setup is already done on this machine.
2. Create a project (or delete the stopped `writing-table` project and create a new one). `writing-table` has no database. Do not point an app at it.
3. Wait until the project status is running.
4. Open the project, then Connect, and copy the project URL. That URL is the only base URL the app needs.
5. Give the agent that URL. Example: `http://habits.localhost:8090`.

Slug rules: lowercase letters, digits, and single hyphens, 1–63 characters, no leading or trailing hyphen. These slugs are reserved: `studio`, `www`, `api`, `mail`, `admin`, `localhost`, `myopenbase`, `ftp`, `smtp`, `imap`, `ns1`, `ns2`, `cdn`, `static`, `assets`, `status`.

The tested PocketBase version is `0.40.6`. Use a PocketBase client compatible with 0.40.

## Point the app at the project URL

Use whatever env name the app already has. The Connect page shows this name, which is only a suggestion:

```bash
VITE_POCKETBASE_URL=http://habits.localhost:8090
```

Do not append `/api` or `/_/`. The client adds `/api` itself.

JavaScript:

```bash
npm install pocketbase
```

```js
import PocketBase from "pocketbase"

const pb = new PocketBase(import.meta.env.VITE_POCKETBASE_URL)

const records = await pb.collection("posts").getList(1, 20)
```

Plain HTTP, same base URL:

```js
const base = import.meta.env.VITE_POCKETBASE_URL
const res = await fetch(`${base}/api/collections/posts/records`)
const data = await res.json()
```

Dart, or any other PocketBase SDK, gets the same base URL and nothing else. There is no studio SDK.

Auth, realtime subscriptions, and file uploads all use that same origin. A file URL looks like `http://<slug>.localhost:8090/api/files/<collection>/<recordId>/<filename>`. Do not rewrite those to `127.0.0.1`.

A healthy project returns:

```json
{"message":"API is healthy.","code":200,"data":{}}
```

from `GET /api/health`. If the body says the project is stopped, start it in the studio. The app cannot start it.

## Three different accounts

Do not mix these up.

| Account | Who uses it | Where it lives |
| --- | --- | --- |
| myOpenBase admin | The human, in the browser, at `studio.localhost` | myOpenBase only. The app never sees this password. |
| Project superuser | Server-side scripts and the PocketBase dashboard at `/_/` | Email is `admin+<slug>@example.com`. Password is on the Connect page behind "Reveal password". |
| App users | The people using the product | The PocketBase `users` collection (or another auth collection) on that project. |

The superuser password must not ship in a frontend, a mobile app, or a public repo. If the app needs data, create a collection and set its API rules so normal users can list, view, create, update, or delete what they should. A fresh PocketBase locks collections down until rules are set. An empty client call that returns 403 is an API-rule problem, not a studio problem.

Superuser login, server-side only:

```js
await pb.collection("_superusers").authWithPassword(email, password)
```

App user login:

```js
await pb.collection("users").authWithPassword(email, password)
```

## Migrations the other agent must generate

Schema changes are JavaScript migration files for PocketBase 0.40. They are not SQL, and they are not pasted into the SQL tab. The SQL tab runs queries. It does not register collections, so a table created there is invisible to `pb.collection(...)`.

When the app needs a new collection, field, rule, or index, the agent outputs one complete migration file. The human pastes that file into the studio and applies it.

### How the human runs it

1. Open the project in the studio. It must be running.
2. Open Migrations. Do not open SQL.
3. Type a short title such as `add posts` and click Add. Leave the kind as SQL. That only picks a starter file. The body will be replaced.
4. The studio creates a file named like `1734278400_add_posts.js`. Select it.
5. Replace the entire editor contents with the file the agent wrote. Click Save.
6. Click Apply pending. The studio snapshots the database, stops PocketBase, runs the migration, and starts it again.
7. The file is then marked applied. Do not edit it. The next change is a new file.

Applied files are read-only. A new change is a new migration, even a one-line rule tweak.

If Apply pending fails, the database is restored and the project is started again. The bad file moves back to drafts, so a restart does not apply it. Fix that file and apply again, or delete it.

### What the agent must output

Every migration answer is two parts:

1. A title the human types in the Add box, in words, such as `add posts`.
2. The full file body, and nothing around it that would be pasted by mistake. No markdown fence inside the file. The human copies from the first line `/// <reference ...` through the closing `})`.

File names the studio accepts look like `1734278400_add_posts.js`: at least 10 digits, an underscore, then lowercase letters, digits, and underscores, ending in `.js`. The Add button generates the number. The agent does not invent a conflicting timestamp. It only supplies the body.

One file contains exactly one `migrate(up, down)` call. Several related collections may share one file when they are created together. After a file has been applied, later changes go in a later file.

### File shape

PocketBase 0.40 uses this shape. Do not use the pre-0.23 form (`migrate((db) => ...)`, `new SchemaField`, `Dao`, or `collection.schema`).

```js
/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  // upgrade
}, (app) => {
  // downgrade, in reverse order
})
```

Both functions receive a transactional `app`. Use that argument. Do not use `$app` inside a migration. The down function must undo the up function: delete collections that were created, remove fields that were added, and restore rules that were changed.

`id`, `created`, and `updated` already exist on every collection. Auth collections also already have `email`, `emailVisibility`, `verified`, `password`, and `tokenKey`. Do not declare those. A new project already has a `users` auth collection. Add fields to it. Do not create a second users collection.

### Create a collection

```js
/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  const users = app.findCollectionByNameOrId("users")

  const posts = new Collection({
    type: "base",
    name: "posts",
    listRule: '@request.auth.id != "" && author = @request.auth.id',
    viewRule: '@request.auth.id != "" && author = @request.auth.id',
    createRule: '@request.auth.id != "" && @request.body.author = @request.auth.id',
    updateRule: '@request.auth.id != "" && author = @request.auth.id',
    deleteRule: '@request.auth.id != "" && author = @request.auth.id',
    fields: [
      { type: "text", name: "title", required: true, min: 1, max: 200 },
      { type: "editor", name: "body", required: true },
      { type: "bool", name: "published" },
      { type: "select", name: "status", required: true, maxSelect: 1, values: ["draft", "published"] },
      { type: "relation", name: "author", required: true, maxSelect: 1, collectionId: users.id, cascadeDelete: false },
    ],
    indexes: [
      "CREATE INDEX idx_posts_author ON posts (author)",
    ],
  })

  app.save(posts)
}, (app) => {
  const posts = app.findCollectionByNameOrId("posts")
  app.delete(posts)
})
```

`collectionId` must be the other collection's id, loaded with `findCollectionByNameOrId`, not the collection's name. Create the target collection in an earlier `app.save` in the same file before referring to it.

Collection `type` is `"base"`, `"auth"`, or `"view"`. Use `"base"` unless the app truly needs another login collection. A view collection also needs `viewQuery` set to a single `SELECT`.

### API rules

Set all five rules on every collection the app uses: `listRule`, `viewRule`, `createRule`, `updateRule`, `deleteRule`.

| Value | Who can do that action |
| --- | --- |
| `null` | Superusers only. This is the safe default. |
| `""` | Everyone, including anonymous visitors. Use this only for public data. |
| `'@request.auth.id != ""'` | Any signed-in user. |
| `'author = @request.auth.id'` | The user stored in the `author` relation. |
| `'@request.auth.id != "" && @request.body.author = @request.auth.id'` | Create only, and only if the new row's `author` is the caller. |

Quote rule strings with single quotes when they contain double quotes. A 403 from the app usually means a rule is still `null` or the filter does not match. Fix it with a new migration. Do not work around it with the superuser in the frontend.

### Add or change a field

```js
/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  const posts = app.findCollectionByNameOrId("posts")
  posts.fields.add(new TextField({ name: "note", required: false, max: 2000 }))
  app.save(posts)
}, (app) => {
  const posts = app.findCollectionByNameOrId("posts")
  posts.fields.removeByName("note")
  app.save(posts)
})
```

Field `type` values and the matching constructors:

| type | Constructor | Options the agent may set |
| --- | --- | --- |
| `text` | `new TextField({...})` | `name`, `required`, `min`, `max`, `pattern` |
| `number` | `new NumberField({...})` | `name`, `required`, `min`, `max`, `onlyInt` |
| `bool` | `new BoolField({...})` | `name` |
| `email` | `new EmailField({...})` | `name`, `required`, `exceptDomains`, `onlyDomains` |
| `url` | `new URLField({...})` | `name`, `required`, `exceptDomains`, `onlyDomains` |
| `editor` | `new EditorField({...})` | `name`, `required`, `maxSize` |
| `date` | `new DateField({...})` | `name`, `required`, `min`, `max` |
| `select` | `new SelectField({...})` | `name`, `required`, `values` (array of strings), `maxSelect` |
| `file` | `new FileField({...})` | `name`, `required`, `maxSelect`, `maxSize` (bytes), `mimeTypes` |
| `relation` | `new RelationField({...})` | `name`, `required`, `collectionId`, `minSelect`, `maxSelect`, `cascadeDelete` |
| `json` | `new JSONField({...})` | `name`, `required`, `maxSize` |
| `geoPoint` | `new GeoPointField({...})` | `name`, `required` |

Inside `new Collection({ fields: [...] })`, plain objects with `type` are fine. When adding a field to a collection that already exists, use the constructor and `fields.add`. Change an existing field with `collection.fields.getByName("title")`, then set properties and `app.save(collection)`.

Do not rename or delete a field the app already has rows for unless the down migration and the app code change together. Prefer adding a field.

### Indexes

Add a string to `collection.indexes`, or call `collection.addIndex(name, unique, columns, where)`.

```js
posts.indexes.push("CREATE UNIQUE INDEX idx_posts_slug ON posts (slug)")
```

Index names must be unique in the database. Prefix them with the collection name.

### Change rules on a collection that already exists

```js
/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  const posts = app.findCollectionByNameOrId("posts")
  posts.listRule = ""
  posts.viewRule = ""
  app.save(posts)
}, (app) => {
  const posts = app.findCollectionByNameOrId("posts")
  posts.listRule = null
  posts.viewRule = null
  app.save(posts)
})
```

### Seed a row

Only after the collection exists, in the same file after `app.save` or in a later file.

```js
const posts = app.findCollectionByNameOrId("posts")
const record = new Record(posts)
record.set("title", "Hello")
record.set("status", "draft")
app.save(record)
```

The down function should find that record and `app.delete` it, or the human accepts that seed data remains.

### SQL inside a migration

Use SQL only to update or delete rows, or to create an index that is not already expressed on the collection. Do not `CREATE TABLE` for data the app will read with the SDK.

```js
app.db().newQuery("UPDATE posts SET status = 'draft' WHERE status = ''").execute()
```

The query is one statement. No `ATTACH`, `DETACH`, `VACUUM`, or `LOAD_EXTENSION`.

### What a bad migration looks like

Reject and rewrite any of these:

- Instructions to paste into the SQL tab, or a bare `CREATE TABLE` / `ALTER TABLE` as the whole change.
- `new SchemaField`, `collection.schema`, `Dao`, or `migrate((db) =>`.
- A missing down function.
- A relation whose `collectionId` is a name string instead of an id.
- Recreating `users`, or declaring `id`, `created`, `updated`, `email`, or `password`.
- `listRule: ""` on private data. Empty string means the public internet can read it.
- Editing a file that the studio already shows as applied.

## Moving an existing PocketBase into a project

Creating a project makes an empty PocketBase. It does not copy this app's old `pb_data`.

Pick one:

- Recreate the schema as migration files, using the format in the section above, and have the human apply them in the Migrations tab.
- If the old PocketBase can make a backup zip (PocketBase's own backup, not a raw copy of `data.db`), start the studio project and restore that zip from the Backups tab. Type the project slug to confirm. Do not also recreate those collections in a migration or the names will collide.

If automigrations are turned on in project settings, collection edits made in `/_/` are written to migration files. Leave that decision to the human. The agent still writes its own migration files for schema the app needs. It does not edit a file the studio generated and already applied.

A new project already has the default `users` auth collection. Do not assume the old app's collections, rules, or records exist until they are recreated or restored.

## Backups of one project

A project is one PocketBase database. Backup and restore apply to that project only. They do not include other projects, and they do not include the myOpenBase admin account.

The human does this in the studio. The app does not call a backup API.

On the project's Backups page, **Download now** builds a zip of that project's records, uploaded files, and schema, then downloads it. **Save a copy** keeps a zip on the server without downloading it. Older zips are listed there too. Each one is tagged Checked or Could not be read. **Upload a copy** adds a zip you already have, and Restore puts the project back to that copy after you type the project name.

Automatic backups are also per project, on that project's Backups page. The human picks one window. PocketBase then creates the zip on its own. The app does not need a cron job, a backup button, or a call to `/api/backups`.

| Window | When it runs |
| --- | --- |
| Off | Never |
| Daily | Every day at 02:00 UTC |
| Weekly | Every Sunday at 02:00 UTC |
| Every two weeks | 1st and 15th of each month at 02:00 UTC |
| Monthly | 1st of each month at 02:00 UTC |
| Every 3 months | 1 January, April, July, and October at 02:00 UTC |
| Every 6 months | 1 January and 1 July at 02:00 UTC |
| Yearly | 1 January at 02:00 UTC |

"Copies to keep" is how many of the newest zips to retain for that project. `0` keeps all of them.

Use both if you want: a window for the unattended copies, and Download now when a zip is needed right now. Do not add a second backup system inside the app. If the product needs a backup, tell the human to open that project in myOpenBase and set the window, or to click Download now. Deleting a project moves it to Recently deleted for 7 days. It is not gone immediately.

The project must be running. A stopped project cannot create a zip until the human starts it.

## What the app must not do

- Do not call `http://studio.localhost:8090/api/...`. Those routes are the manager. They require the studio session cookie and are not an app API.
- Do not call `POST /api/_studio/sql/exec` on the project URL. The proxy returns 403.
- Do not bind the app to `127.0.0.1:<some high port>`. Those ports are internal. The public address is always `http://<slug>.localhost:8090` locally.
- Do not commit the superuser password or the studio password.
- Do not put PocketBase files (`pb_data`, `pb_hooks`, `pb_migrations`) inside the app repo and expect the studio to read them. The studio owns those directories. The agent writes the migration source, and the human pastes it into the Migrations tab.

## Production, when there is a domain

The human installs the studio on the VPS and points a wildcard DNS record at it: `*.example.com` and `example.com` as A records to that server. Then:

- myOpenBase: `https://studio.example.com`
- Each app: `https://<slug>.example.com`

TLS is issued for those hostnames automatically. The app's env becomes `https://<slug>.example.com` with no port. Same client code.

Each app can live on a different host (another VPS, a static site, a phone). Only the PocketBase URL has to be reachable from that app. The app does not need to run on the same machine as the studio.

## Checklist for the agent changing the app

1. Get the running project URL from the human (Connect page). Confirm `GET <url>/api/health` returns the healthy JSON above.
2. Replace the old PocketBase base URL with that value. Search for `127.0.0.1:8090`, `localhost:8090`, and any hardcoded PocketBase origin.
3. Keep using `pocketbase` (or the app's existing PocketBase SDK). Do not add a client for the studio.
4. For every collection, field, rule, or index the app needs, output one PocketBase 0.40 migration file as specified above. The human pastes it into Migrations, saves, and clicks Apply pending. Do not send raw SQL for schema, and do not tell them to use the SQL tab for this.
5. Use `users` (or the app's auth collection) for end-user auth. Use `_superusers` only in server code, with the password the human reveals on Connect.
6. Build file and realtime URLs from the same base URL.
7. Do not commit secrets. Document the env var in the app's example env file with an empty value and a comment that points at the Connect page.
8. Do not add backup code to the app. Tell the human that each project has Download now, Save a copy, and an automatic window on that project's Backups page. Off-site copies, if the human set a bucket on Server, are extra copies of those zips.
