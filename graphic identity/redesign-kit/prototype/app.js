/* Clickable reference. All data here is sample data and nothing talks to a server. */
const APP_NAME = 'myOpenBase';             // Change the name here once
const SLOGAN = 'Databases without the drama.'; // Sign-in screen only
const $ = (s, r = document) => r.querySelector(s);
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const icon = (n, c = '') => `<svg class="icon ${c}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[n]}</svg>`;
const COLORS = ['blue', 'moss', 'rust', 'plum', 'ochre', 'teal'];
const glyph = (c, on = true) => `<svg class="glyph" viewBox="0 0 64 64" aria-hidden="true"><rect x="12" y="${on ? 5 : 15}" width="22" height="30" rx="6" fill="var(--pocket-${c})" ${on ? '' : 'opacity=".55"'}/><path fill="var(--pocket-${c})" d="M6 30a5 5 0 0 1 5-5h42a5 5 0 0 1 5 5v10c0 13-11 20-26 20S6 53 6 40z"/><path d="M8 25h48" stroke="var(--surface)" stroke-width="3"/></svg>`;
const mark = () => `<svg viewBox="0 0 64 64" aria-hidden="true"><rect x="11" y="4" width="13" height="32" rx="3.500" fill="#F0A02F"/><rect x="25.500" y="15.500" width="13" height="20" rx="3.500" fill="var(--pocket-blue)"/><rect x="40" y="10" width="13" height="26" rx="3.500" fill="var(--pocket-teal)"/><path fill="var(--denim)" d="M6 28a4 4 0 0 1 4-4h44a4 4 0 0 1 4 4v12c0 13-11 20-26 20S6 53 6 40z"/><path fill="none" stroke="var(--on-denim)" stroke-width="2.200" stroke-linecap="round" stroke-dasharray="4.200 4.400" d="M12.500 31v9c0 9.300 8 13.800 19.500 13.800S51.500 49.300 51.500 40v-9"/></svg>`;

const P = (id, color, status, env, size, up, backup, extra = {}) => ({ id, color, status, env, size, up, backup, version: '0.40.6', url: env === 'Local' ? `http://${id}.localhost:8090` : `https://${id}.example.com`, schedule: backup ? 'Every day' : 'Off', keep: 3, auto: false, copies: backup ? [{ n: `${id}-dec-15.zip`, t: 'Today, 3:00 AM', s: size, how: 'Automatic' }, { n: `${id}-dec-14.zip`, t: 'Yesterday, 3:00 AM', s: size, how: 'Automatic' }, { n: `before-recipes.zip`, t: 'Dec 12, 4:18 PM', s: size, how: 'Saved by you' }] : [], ...extra });
const S = {
  projects: [
    P('writin-table', 'blue', 'running', 'Local', '1.6 MB', '2 minutes', null),
    P('recipe-box', 'rust', 'running', 'Live', '48 MB', '12 days', 'Today, 3:00 AM'),
    P('club-signups', 'moss', 'running', 'Live', '9.2 MB', '31 days', 'Today, 3:00 AM'),
    P('photo-archive', 'plum', 'problem', 'Live', '612 MB', null, 'Yesterday, 3:00 AM', { problem: 'Stopped 3 times in the last 5 minutes.' }),
    P('trail-notes', 'teal', 'stopped', 'Local', '3.1 MB', null, 'Dec 2, 3:00 AM'),
  ],
  migrations: [
    { f: '003_add_servings.sql', s: 'Pending', sql: 'ALTER TABLE recipes ADD COLUMN servings INTEGER DEFAULT 2;' },
    { f: '002_add_tags.sql', s: 'Applied', t: 'Dec 12', sql: "ALTER TABLE recipes ADD COLUMN tags TEXT DEFAULT '';" },
    { f: '001_create_recipes.sql', s: 'Applied', t: 'Dec 3', sql: "CREATE TABLE recipes (\n  id TEXT PRIMARY KEY,\n  title TEXT NOT NULL,\n  minutes INTEGER\n);" },
  ],
  pick: 0, write: false, ran: false, sqlTab: 'Tables', sql: "SELECT id, title, minutes, created\nFROM recipes\nORDER BY created DESC\nLIMIT 20;",
  snippet: 'JavaScript', logFilter: 'All', logText: '', paused: false, reveal: false, cleared: false,
  audit: [
    ['Today', 'You created writin-table', 'project.create', '8:11 AM', 'plus'], ['Today', 'You deleted writing-table', 'project.delete', '8:10 AM', 'trash'],
    ['Today', 'You signed in', 'auth.login', '7:37 AM', 'key'], ['Today', 'You set up this panel', 'auth.setup', '7:37 AM', 'check'],
  ],
};
const WORD = { running: 'Running', stopped: 'Stopped', problem: 'Needs attention' };
const status = s => `<span class="status status-${s}">${icon('status-' + s)}${WORD[s]}</span>`;
const note = (kind, ic, html) => `<div class="note note-${kind}">${icon(ic)}<div>${html}</div></div>`;
const envTag = p => `<span class="tag">${p.env}</span>`;

/* Screens */
const route = () => { const [path, q = ''] = location.hash.replace(/^#\/?/, '').split('?'); return { parts: path.split('/').filter(Boolean), q: new URLSearchParams(q) }; };
const project = () => S.projects.find(p => p.id === route().parts[1]);
const SECTIONS = [['overview', 'Overview'], ['connect', 'Connect'], ['sql', 'SQL'], ['migrations', 'Migrations'], ['backups', 'Backups'], ['logs', 'Logs'], ['settings', 'Settings']];

function shell(body, p, here) {
  const link = (href, ic, t, on, extra = '') => `<a href="#/${href}" ${on ? 'aria-current="page"' : ''}>${icon(ic)}${t}${extra}</a>`;
  return `<a class="skip" href="#main" data-act="skip">Skip to content</a><div class="shell">
  <aside class="side" id="side">
    <a class="brand" href="#/projects">${mark()}<span>${APP_NAME}</span></a>
    ${p ? `<div class="stack" style="gap:12px"><button class="switcher" data-act="finder" id="switcher" aria-label="${p.id}, ${WORD[p.status]}. Switch project">${glyph(p.color, p.status !== 'stopped')}<span><b>${p.id}</b>${status(p.status)}</span>${icon('down')}</button>
    <nav class="nav" aria-label="${p.id}">${SECTIONS.map(([k, t]) => link(`p/${p.id}/${k}`, k, t, here === k, k === 'migrations' && pend(p) ? `<span class="tag tag-wait">${pend(p)} pending</span>` : '')).join('')}</nav></div>` : ''}
    <nav class="nav ${p ? 'side-end' : ''}" aria-label="Panel">${link('projects', 'projects', 'All projects', here === 'projects')}${link('audit', 'audit', 'Audit log', here === 'audit')}${link('account', 'account', 'Account', here === 'account')}
      <button data-act="theme" id="theme">${icon(isDark() ? 'sun' : 'moon')}${isDark() ? 'Light theme' : 'Dark theme'}</button></nav>
  </aside><button class="scrim" data-act="menu" aria-label="Close menu" tabindex="-1"></button>
  <main class="main" id="main"><div class="page">
    <div class="topbar"><button class="btn btn-icon mobile-only" data-act="menu" id="menu" aria-label="Menu">${icon('menu')}</button>
      ${p ? `<span class="row"><span class="strong">${p.id}</span>${envTag(p)}</span>` : ''}
      <button class="btn push" data-act="finder" id="finder-btn">${icon('search')}<span class="desktop-only">Find</span><span class="kbd desktop-only">⌘K</span><span class="sr">Find a project or page</span></button>
      ${p ? `<button class="btn" data-act="say" data-say="Opens the PocketBase admin in a new tab" id="admin">${icon('external')}<span class="desktop-only">Open PocketBase admin</span><span class="sr">Open PocketBase admin in a new tab</span></button>` : ''}</div>
    ${body}</div></main></div>`;
}
const head = (t, d, acts = '') => `<header class="head"><div class="stack-sm"><h1 tabindex="-1">${t}</h1>${d ? `<p class="soft measure">${d}</p>` : ''}</div><div class="row">${acts}</div></header>`;
const pend = p => p.id === 'recipe-box' ? S.migrations.filter(m => m.s === 'Pending').length : 0;

const V = {
  projects() {
    const empty = route().q.has('empty'), list = empty ? [] : S.projects, r = list.filter(p => p.status === 'running').length, bad = list.filter(p => p.status === 'problem').length;
    if (empty) return shell(`${head('Projects')}<div class="empty"><svg width="120" height="120" viewBox="0 0 64 64" aria-hidden="true">${mark().replace(/<\/?svg[^>]*>/g, '')}</svg><h2>Create your first database</h2><p class="soft measure">Each project gets its own PocketBase, kept apart from the others. It takes a few seconds.</p><button class="btn btn-primary" data-act="new" id="new">${icon('plus')}New project</button></div>`, null, 'projects');
    return shell(`${head('Projects', `${r} of ${list.length} running.${bad ? ` ${bad} needs attention.` : ''}`, `<button class="btn btn-primary" data-act="new" id="new">${icon('plus')}New project</button>`)}
    <ul class="pockets">${list.map(p => `<li class="pocket" data-status="${p.status}" style="--pocket:var(--pocket-${p.color})"><span class="pocket-tab"></span><div class="pocket-front">
      <div class="stack-sm"><div class="row between" style="flex-wrap:nowrap"><h2 style="font:var(--type-subheading);font-size:1.25rem"><a class="pocket-name" href="#/p/${p.id}/overview">${p.id}</a></h2>${envTag(p)}</div><p class="small soft">${p.status === 'problem' ? p.problem : p.backup ? `Last backup ${p.backup.toLowerCase().replace('am', 'AM').replace('dec', 'Dec')}` : 'No backups yet'}</p></div>
      <div class="row between pocket-foot">${status(p.status)}${p.status === 'stopped' ? `<button class="btn" data-act="start" data-id="${p.id}" id="start-${p.id}">${icon('play')}Start<span class="sr"> ${p.id}</span></button>` : `<span class="small soft">${p.size}</span>`}</div></div></li>`).join('')}</ul>`, null, 'projects');
  },
  overview(p) {
    const on = p.status === 'running', bad = p.status === 'problem';
    const todo = [!p.connected && ['plug', 'connect', 'Connect an app', 'Copy the address and a few lines of code', `#/p/${p.id}/connect`], p.schedule === 'Off' && ['x', 'backups', 'Turn on automatic backups', 'Nothing is being saved for this project yet', `#/p/${p.id}/backups`], pend(p) && ['x', 'migrations', 'Apply 1 pending migration', '003_add_servings.sql', `#/p/${p.id}/migrations`]].filter(Boolean);
    const acts = { 'writin-table': [['Project created', '8:11 AM today', 'plus']], 'recipe-box': [['Backup saved', '3:00 AM today', 'backups'], ['Migration 002_add_tags.sql applied', 'Dec 12, 4:20 PM', 'migrations'], ['Backup before-recipes.zip saved by you', 'Dec 12, 4:18 PM', 'backups']] }[p.id] || [['Project created', 'Nov 14', 'plus']];
    return shell(`<h1 class="sr" tabindex="-1">Overview</h1><div class="stack-lg"><section class="hero" data-status="${p.status}" style="--pocket:var(--pocket-${p.color})"><span class="pocket-tab"></span><div class="hero-front">
      <div class="row row-wide between"><h2 class="hero-line"><span class="status-${p.status}">${icon('status-' + p.status)}</span>${p.id} ${on ? 'is running' : bad ? 'needs attention' : 'is stopped'}</h2>
      <div class="row">${on ? `<button class="btn" data-act="restart" id="restart">${icon('restart')}Restart</button><button class="btn" data-act="stop" id="stop">${icon('stop')}Stop</button>` : bad ? `<a class="btn" href="#/p/${p.id}/logs">${icon('logs')}See logs</a><button class="btn btn-primary" data-act="start" data-id="${p.id}" id="start">${icon('restart')}Restart</button>` : `<button class="btn btn-primary" data-act="start" data-id="${p.id}" id="start">${icon('play')}Start</button>`}</div></div>
      ${on ? '' : note(bad ? 'danger' : 'caution', 'warning', bad ? `<p class="strong">${p.problem}</p><p>Apps may not be able to reach it. The logs show what happened each time.</p>` : '<p class="strong">Apps cannot reach this database while it is stopped.</p><p>Your data is safe. Start it whenever you need it.</p>')}
      <div class="addr-bar"><code>${p.url}</code><button class="btn" data-copy="${p.url}" id="copy-url">${icon('copy')}Copy address</button></div>
      <dl class="facts"><div><dt>${on ? 'Running for' : 'Last ran'}</dt><dd>${on ? p.up : 'Today'}</dd></div><div><dt>Size on disk</dt><dd>${p.size}</dd></div><div><dt>Last backup</dt><dd>${p.backup || 'Never'}</dd></div><div><dt>PocketBase</dt><dd>${p.version}</dd></div></dl></div></section>
      <div class="cols">${todo.length ? `<section class="stack"><h2>Next for this project</h2><div class="list">${todo.map(t => `<a class="item" style="text-decoration:none;color:inherit" href="${t[4]}">${icon(t[1])}<span class="grow"><span class="strong" style="display:block">${t[2]}</span><span class="small soft">${t[3]}</span></span>${icon('right')}</a>`).join('')}</div></section>` : ''}
      <section class="stack"><h2>Recent activity</h2><div class="list plain">${acts.map(a => `<div class="item">${icon(a[2])}<span class="grow">${a[0]}<br><span class="small soft">${a[1]}</span></span></div>`).join('')}</div></section></div></div>`, p, 'overview');
  },
  connect(p) {
    const code = { JavaScript: `import PocketBase from "pocketbase"\n\nconst pb = new PocketBase(import.meta.env.VITE_POCKETBASE_URL)\nconst records = await pb.collection("posts").getList(1, 20)`, Fetch: `const res = await fetch("${p.url}/api/collections/posts/records")\nconst data = await res.json()` };
    const box = (t, id) => `<div class="codewrap"><pre class="codebox" tabindex="0">${esc(t)}</pre><button class="btn" data-copy="${esc(t)}" id="${id}">${icon('copy')}Copy</button></div>`;
    return shell(`${head('Connect an app', 'Three things to paste into the app that will use this database.')}<div class="stack-lg" style="max-width:820px">
      ${p.env === 'Local' ? note('caution', 'warning', `<p class="strong">This address only works on this computer.</p><p>An app hosted somewhere else will not reach it. Give the project a public address first.</p>`) : ''}
      ${p.status !== 'running' ? note('caution', 'warning', `<p class="strong">This database is not running.</p><p>You can copy everything now, but the app will not connect until you start it.</p>`) : ''}
      <ol class="steps"><li><div><h2>Copy the address</h2>${box(p.url, 'c1')}</div></li>
      <li><div><h2>Add it to the app’s .env file</h2>${box('VITE_POCKETBASE_URL=' + p.url, 'c2')}<p class="small soft">The VITE_ prefix is for Vite apps. Other frameworks use their own prefix.</p></div></li>
      <li><div><h2>Read some records</h2><div class="tabs" role="group" aria-label="Code example">${Object.keys(code).map(k => `<button aria-pressed="${S.snippet === k}" data-act="snippet" data-v="${k}" id="sn-${k}">${k}</button>`).join('')}</div>${S.snippet === 'JavaScript' ? box('npm install pocketbase', 'c3') : ''}${box(code[S.snippet], 'c4')}<p class="small soft">Replace posts with the name of one of your tables.</p></div></li></ol>
      <section class="panel stack"><div class="row">${icon('lock')}<h2>Superuser sign-in</h2></div><p class="measure">This account can read and change everything in ${p.id}. Use it in the PocketBase admin or on a server. Never put it in code that runs in a browser.</p>
      <div class="addr-bar"><code>admin+${p.id}@example.com</code><button class="btn" data-copy="admin+${p.id}@example.com" id="c5">${icon('copy')}Copy email</button></div>
      <div class="addr-bar"><code>${S.reveal ? 'sample-password' : '••••••••••••'}</code><button class="btn" data-act="reveal" id="reveal">${icon(S.reveal ? 'eye-off' : 'eye')}${S.reveal ? 'Hide' : 'Show password'}</button></div></section></div>`, p, 'connect');
  },
  sql(p) {
    const sys = ['_authOrigins', '_collections', '_externalAuths', '_mfas', '_migrations', '_otps', '_params', '_superusers'], mine = p.id === 'recipe-box' ? ['recipes', 'users'] : ['users'];
    const left = { Tables: `<div>${mine.map(t => `<button class="pick code" data-act="table" data-v="${t}">${icon('table')}${t}</button>`).join('')}<details><summary>${icon('right', 'icon-sm')}System tables</summary>${sys.map(t => `<button class="pick code" data-act="table" data-v="${t}">${t}</button>`).join('')}</details></div>`, Saved: '<p class="soft" style="padding:8px 12px">Nothing saved yet. Save a query to keep it here.</p>', History: S.ran ? `<button class="pick code" data-act="say" data-say="Query placed in the editor">${esc(S.sql.split('\n')[0])}</button>` : '<p class="soft" style="padding:8px 12px">Queries you run will show up here.</p>' }[S.sqlTab];
    const rows = [['r7k2m9x1', 'Black bean soup', 45, '2026-12-14'], ['p3v8q0d5', 'Corn tortillas', 30, '2026-12-11'], ['b1n6t4w8', 'Plantains in mole', 50, '2026-12-09'], ['z5c0h7j2', 'Pepián', 90, '2026-12-03']];
    return shell(`${head('SQL', 'Look at your rows. Nothing changes unless you turn on write mode.')}<div class="split">
      <div class="stack"><div class="tabs" role="group" aria-label="Show">${['Tables', 'Saved', 'History'].map(t => `<button aria-pressed="${S.sqlTab === t}" data-act="sqltab" data-v="${t}" id="t-${t}">${t}</button>`).join('')}</div>${left}</div>
      <div class="stack" style="gap:24px"><div class="editor" data-write="${S.write}"><label class="sr" for="sql">SQL statement</label><textarea id="sql" spellcheck="false">${esc(S.sql)}</textarea><div class="editor-bar">
        <button class="btn btn-primary" data-act="run" id="run">${icon(S.write ? 'pencil' : 'play')}${S.write ? 'Run and change data' : 'Run'}</button><span class="kbd desktop-only">⌘ Enter</span><button class="btn btn-plain" data-act="say" data-say="Query saved">${icon('save')}Save query</button>
        <button class="switch" style="margin-left:auto" role="switch" aria-checked="${S.write}" data-act="write" id="write"><i></i>Write mode</button></div></div>
        ${S.write ? note('caution', 'pencil', '<p class="strong">Write mode is on.</p><p>Statements can change or delete rows in ' + p.id + '. It turns off when you leave this page.</p>') : ''}
        ${S.ran ? `<section class="stack"><div class="row between"><h2>4 rows</h2><span class="small soft">Took 3 ms</span></div><div class="table-wrap" tabindex="0" role="region" aria-label="Results"><table><thead><tr><th>id</th><th>title</th><th class="num">minutes</th><th>created</th></tr></thead><tbody>${rows.map(r => `<tr>${r.map((c, i) => `<td ${i === 2 ? 'class="num"' : ''}>${c}</td>`).join('')}</tr>`).join('')}</tbody></table></div></section>` : `<p class="soft">Results will appear here. Choose a table to start with its first 20 rows.</p>`}</div></div>`, p, 'sql');
  },
  migrations(p) {
    const list = p.id === 'recipe-box' ? S.migrations : [], n = pend(p), m = list[S.pick] || list[0];
    const add = `<button class="btn ${n ? '' : 'btn-primary'}" data-act="newmig" id="newmig">${icon('plus')}New migration</button>`, apply = n ? `<button class="btn btn-primary" data-act="apply" id="apply">${icon('play')}Review and apply ${n}</button>` : '';
    if (!list.length) return shell(`${head('Migrations', 'Changes to the structure of this database, kept as files.')}<div class="empty">${icon('migrations').replace('class="icon "', 'class="icon" style="width:48px;height:48px;color:var(--denim)"')}<h2>No migrations yet</h2><p class="soft measure">Paste SQL that creates or changes a table. You can review it before it runs.</p>${add}</div>`, p, 'migrations');
    const last = list.find(x => x.s === 'Applied');
    return shell(`${head('Migrations', n ? `${n} change is waiting. It has not touched the database yet.` : 'Everything is applied.', add + apply)}<div class="split split-wide">
      <nav class="stack-sm" aria-label="Migration files">${list.map((x, i) => `<button class="pick code" aria-current="${x === m}" data-act="pick" data-v="${i}" id="m-${i}">${x.f}<span class="tag ${x.s === 'Applied' ? 'tag-ok' : 'tag-wait'}">${x.s}</span></button>`).join('')}</nav>
      <section class="stack"><div class="row between"><h2 class="code" style="font-size:1.125rem;font-weight:650">${m.f}</h2><span class="small soft">${m.s === 'Applied' ? `Applied ${m.t}. Files cannot be edited after they run.` : 'You can still edit this file.'}</span></div>
      ${m.s === 'Applied' ? `<pre class="codebox" tabindex="0" style="min-height:200px">${esc(m.sql)}</pre>` : `<div class="editor"><label class="sr" for="mig">Migration SQL</label><textarea id="mig" style="min-height:200px" spellcheck="false">${esc(m.sql)}</textarea><div class="editor-bar"><button class="btn" data-act="say" data-say="Migration saved">Save file</button></div></div>`}
      ${m === last ? `<div><button class="btn" data-act="rollback" id="rollback">${icon('undo')}Roll back this migration</button></div>` : ''}</section></div>`, p, 'migrations');
  },
  backups(p) {
    const on = p.schedule !== 'Off';
    return shell(`${head('Backups', on ? `Saved ${p.schedule.toLowerCase()}. The newest ${p.keep} automatic copies are kept.` : 'This project has no automatic backups.', `<button class="btn" data-act="say" data-say="Downloading ${p.id}.zip">${icon('download')}Download now</button><button class="btn btn-primary" data-act="savecopy" id="savecopy">${icon('plus')}Save a copy</button>`)}<div class="cols">
      <section class="stack"><h2>Saved copies</h2>${p.copies.length ? `<ul class="list">${p.copies.map((c, i) => `<li class="item">${icon('backups')}<div class="grow"><p class="strong">${c.t}</p><p class="small soft">${c.how}, ${c.s}</p></div><button class="btn btn-icon btn-plain" aria-label="Download copy from ${c.t}" data-act="say" data-say="Downloading ${c.n}">${icon('download')}</button><button class="btn" data-act="restore" data-v="${i}" id="r-${i}">Restore<span class="sr"> copy from ${c.t}</span></button></li>`).join('')}</ul>` : `<div class="panel stack-sm"><p class="strong">No copies yet</p><p class="soft">Save one now, or turn on automatic backups and the first will arrive by itself.</p></div>`}</section>
      <section class="panel stack"><h2>Automatic backups</h2><div class="field"><label for="sched">How often</label><select class="select" id="sched">${['Off', 'Every day', 'Every week'].map(o => `<option ${o === p.schedule ? 'selected' : ''}>${o}</option>`).join('')}</select></div><div class="field"><label for="keep">Copies to keep</label><input class="input" id="keep" type="number" min="1" max="30" value="${p.keep}"></div><button class="btn" data-act="sched" id="schedsave">Save schedule</button><p class="small soft">Copies are stored on this server. Download one now and then, so you have a copy if the server is lost.</p></section></div>`, p, 'backups');
  },
  logs(p) {
    const base = [['12:36:06', 'info', 'Started and ready for apps'], ['12:36:05', 'info', 'Restarting because pb_hooks/_studio.pb.js changed'], ['12:35:32', 'info', 'Started and ready for apps']];
    const bad = [['12:41:18', 'error', 'Could not write to the database. The disk is full.'], ['12:41:18', 'info', 'Stopped'], ['12:39:52', 'error', 'Could not write to the database. The disk is full.'], ['12:39:51', 'info', 'Started and ready for apps'], ['12:38:20', 'error', 'Could not write to the database. The disk is full.'], ['12:38:19', 'info', 'Started and ready for apps']];
    const all = S.cleared ? [] : p.status === 'problem' ? bad : base, list = all.filter(l => (S.logFilter === 'All' || l[1] === 'error') && l[2].toLowerCase().includes(S.logText.toLowerCase()));
    return shell(`${head('Logs', S.paused ? 'Paused. New lines are waiting.' : 'Live. The newest line is at the top.', `<button class="btn" data-act="pause" id="pause">${icon(S.paused ? 'play' : 'pause')}${S.paused ? 'Resume' : 'Pause'}</button><button class="btn" data-act="clear" id="clear">Clear view</button>`)}<div class="stack">
      <div class="row row-wide"><div class="tabs" role="group" aria-label="Show">${['All', 'Errors'].map(t => `<button aria-pressed="${S.logFilter === t}" data-act="logf" data-v="${t}" id="l-${t}">${t}</button>`).join('')}</div><div class="searchbox">${icon('search')}<label class="sr" for="logq">Search logs</label><input class="input" id="logq" placeholder="Search logs" value="${esc(S.logText)}"></div></div>
      <div class="logbox" tabindex="0" role="region" aria-label="Log lines">${list.length ? list.map(l => `<div class="logline" data-kind="${l[1]}"><time class="soft">${l[0]}</time><span class="${l[1] === 'error' ? 'status-problem strong' : 'soft'}">${l[1] === 'error' ? 'Error' : 'Info'}</span><span>${l[2]}</span></div>`).join('') : `<p class="soft" style="padding:12px">${S.cleared ? 'View cleared. New lines will appear here. The log file on the server is untouched.' : S.logFilter === 'Errors' && !S.logText ? 'No errors. That is good news.' : 'No lines match.'}</p>`}</div></div>`, p, 'logs');
  },
  settings(p) {
    return shell(`${head('Settings')}<div class="stack-lg" style="max-width:720px">
      <section class="panel stack"><h2>Project</h2><fieldset class="swatches"><legend>Color</legend>${COLORS.map(c => `<label><input type="radio" name="col" value="${c}" ${c === p.color ? 'checked' : ''} aria-label="${c}">${glyph(c)}</label>`).join('')}</fieldset><p class="small soft">The color shows in the sidebar and project list, so you can tell at a glance which database you are in.</p><div><button class="btn" data-act="clone" id="clone">${icon('clone')}Clone this project</button></div></section>
      <section class="panel stack"><h2>PocketBase version</h2><p>This project runs ${p.version}. Other projects keep their own version.</p><div><button class="btn" data-act="upgrade" id="upgrade">Change version</button></div></section>
      <section class="panel stack"><h2>Automigrations</h2><button class="switch" role="switch" aria-checked="${p.auto}" data-act="auto" id="auto"><i></i>Record changes made in the PocketBase admin</button><p class="soft measure">When you edit a table there, a migration file is written for you. It shows up under Migrations.</p></section>
      <section class="panel panel-danger stack"><h2>Delete project</h2><p class="measure">Removes ${p.id}, its records and its files from this server. This cannot be undone.</p><div><button class="btn btn-danger" data-act="delete" id="delete">${icon('trash')}Delete project</button></div></section></div>`, p, 'settings');
  },
  account() {
    return shell(`${head('Account', 'You are the only administrator of this panel.')}<div class="stack-lg" style="max-width:720px"><section class="panel stack"><h2>Protect your sign-in</h2><p class="measure">This panel holds every database. Add a code from an authenticator app, so a password alone is not enough to get in.</p><div><button class="btn btn-primary" data-act="say" data-say="Opens authenticator setup">${icon('shield')}Set up authenticator</button></div></section><section class="panel stack"><h2>Signed in as</h2><p>you@example.com</p><div><a class="btn" href="#/signin">${icon('signout')}Sign out</a></div></section></div>`, null, 'account');
  },
  audit() {
    const days = [...new Set(S.audit.map(a => a[0]))];
    return shell(`${head('Audit log', 'Everything done from this panel, newest first.')}<div class="stack-lg" style="max-width:820px">${days.map(d => `<section class="stack"><h2>${d}</h2><ul class="list">${S.audit.filter(a => a[0] === d).map(a => `<li class="item">${icon(a[4])}<div class="grow"><p class="strong">${a[1]}</p><p class="code soft">${a[2]}</p></div><time class="soft">${a[3]}</time></li>`).join('')}</ul></section>`).join('')}</div>`, null, 'audit');
  },
  setup: () => `<main class="gate"><form class="gate-box" data-form="setup" novalidate>${mark()}<div class="stack-sm"><h1 tabindex="-1">Set up your panel</h1><p class="soft">Create the one account that manages every database on this server. You only do this once.</p></div>
    <div class="field"><label for="e">Email</label><input class="input" id="e" type="email" autocomplete="username"></div><div class="field"><label for="pw">Password</label><input class="input" id="pw" type="password" autocomplete="new-password" aria-describedby="pwh"><p class="small soft" id="pwh">At least 12 characters. A short sentence works well.</p></div><div class="field"><label for="pw2">Password again</label><input class="input" id="pw2" type="password" autocomplete="new-password"></div><p class="error" role="alert" hidden></p><button class="btn btn-primary btn-block">Create account</button></form></main>`,
  signin: () => `<main class="gate"><form class="gate-box" data-form="signin" novalidate>${mark()}<div class="stack-sm"><h1 tabindex="-1">Sign in to ${APP_NAME}</h1><p class="soft">${SLOGAN}</p></div><div class="field"><label for="e">Email</label><input class="input" id="e" type="email" autocomplete="username"></div><div class="field"><label for="pw">Password</label><input class="input" id="pw" type="password" autocomplete="current-password"></div><p class="error" role="alert" hidden></p><button class="btn btn-primary btn-block">Sign in</button></form></main>`,
};

/* Dialogs */
function dialog(title, body, go, opt = {}) {
  const d = document.createElement('dialog'); d.setAttribute('aria-labelledby', 'dt');
  d.innerHTML = `<form method="dialog" novalidate><h2 id="dt">${title}</h2>${body}<div class="dialog-end"><button type="button" class="btn" data-x>Cancel</button><button class="btn ${opt.danger ? 'btn-danger' : 'btn-primary'}" ${opt.match ? 'disabled' : ''} data-go>${go}</button></div></form>`;
  $('#dialogs').append(d); d.addEventListener('close', () => d.remove()); $('[data-x]', d).onclick = () => d.close();
  if (opt.match) $('#match', d).oninput = e => { $('[data-go]', d).disabled = e.target.value !== opt.match; };
  $('form', d).onsubmit = e => { if (opt.check && !opt.check(d)) { e.preventDefault(); return; } const v = opt.read?.(d); setTimeout(() => opt.done?.(v)); };
  d.showModal(); return d;
}
const typeName = id => `<div class="field"><label for="match">Type ${id} to confirm</label><input class="input code" id="match" autocomplete="off" spellcheck="false"></div>`;
const copyFirst = '<label class="check"><input type="checkbox" checked><span><span class="strong">Save a copy first</span><br><span class="small soft">You can restore it from Backups if something goes wrong.</span></span></label>';
function finder() {
  const d = document.createElement('dialog'); d.className = 'finder'; d.setAttribute('aria-label', 'Find a project or page');
  const p = project(), all = [...S.projects.map(x => ({ t: x.id, s: WORD[x.status], h: `#/p/${x.id}/overview`, g: glyph(x.color, x.status !== 'stopped') })), ...(p ? SECTIONS.map(([k, t]) => ({ t, s: 'in ' + p.id, h: `#/p/${p.id}/${k}`, g: icon(k) })) : []), { t: 'All projects', s: '', h: '#/projects', g: icon('projects') }, { t: 'Audit log', s: '', h: '#/audit', g: icon('audit') }, { t: 'Account', s: '', h: '#/account', g: icon('account') }];
  d.innerHTML = `<div class="dialog"><div class="row" style="flex-wrap:nowrap"><div class="searchbox">${icon('search')}<label class="sr" for="fq">Find</label><input class="input" id="fq" placeholder="Find a project or page" autocomplete="off"></div><button class="btn btn-icon" aria-label="Close" data-x>${icon('close')}</button></div><nav class="nav" style="max-height:50vh;overflow:auto;padding:4px"></nav></div>`;
  const draw = q => { const l = all.filter(x => (x.t + ' ' + x.s).toLowerCase().includes(q.toLowerCase())); $('nav', d).innerHTML = l.map(x => `<a href="${x.h}">${x.g}${x.t}<span class="small soft" style="margin-left:auto">${x.s}</span></a>`).join('') || '<p class="soft" style="padding:12px">Nothing with that name.</p>'; };
  draw(''); $('#dialogs').append(d); d.onclose = () => d.remove(); $('[data-x]', d).onclick = () => d.close(); $('#fq', d).oninput = e => draw(e.target.value);
  $('nav', d).onclick = e => e.target.closest('a') && d.close();
  d.onkeydown = e => { const l = [...d.querySelectorAll('nav a')], i = l.indexOf(document.activeElement); if (e.key === 'ArrowDown') { e.preventDefault(); l[Math.min(i + 1, l.length - 1)]?.focus(); } if (e.key === 'ArrowUp') { e.preventDefault(); i > 0 ? l[i - 1].focus() : $('#fq', d).focus(); } if (e.key === 'Enter' && document.activeElement.id === 'fq') l[0]?.click(); };
  d.showModal(); $('#fq', d).focus();
}

/* Actions */
const isDark = () => (document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')) === 'dark';
let tt; const toast = m => { const t = $('#toast'); t.textContent = m; t.classList.add('on'); clearTimeout(tt); tt = setTimeout(() => t.classList.remove('on'), 2600); };
const logIt = (t, c, i) => S.audit.unshift(['Today', t, c, 'Just now', i]);
const setStatus = (p, s) => { p.status = s; p.up = 'a few seconds'; };
const A = {
  skip: () => $('#main h1')?.focus(), menu: () => { const on = document.body.classList.toggle('menu-open'); if (on) $('.brand').focus(); else $('#menu')?.focus(); }, finder, say: e => toast(e.dataset.say),
  theme() { document.documentElement.dataset.theme = isDark() ? 'light' : 'dark'; draw(); },
  start(e) { const p = S.projects.find(x => x.id === e.dataset.id); setStatus(p, 'running'); logIt(`You started ${p.id}`, 'project.start', 'play'); draw(); toast(`${p.id} is running`); },
  restart() { const p = project(); setStatus(p, 'running'); draw(); toast(`${p.id} restarted`); },
  stop() { const p = project(); dialog(`Stop ${p.id}?`, '<p>Apps that use it will not be able to read or save anything until you start it again. Your data stays where it is.</p>', 'Stop database', { done() { setStatus(p, 'stopped'); logIt(`You stopped ${p.id}`, 'project.stop', 'stop'); draw(); toast(`${p.id} is stopped`); } }); },
  new() { dialog('New project', `<div class="field"><label for="nm">Name</label><input class="input" id="nm" autocomplete="off" spellcheck="false" aria-describedby="nh"><p class="small soft" id="nh">Small letters, numbers and hyphens. It becomes part of the address.</p><p class="error" role="alert" hidden></p></div><fieldset class="swatches"><legend>Color</legend>${COLORS.map((c, i) => `<label><input type="radio" name="col" value="${c}" ${i === 4 ? 'checked' : ''} aria-label="${c}">${glyph(c)}</label>`).join('')}</fieldset>`, 'Create project', {
    check(d) { const v = $('#nm', d).value, er = $('.error', d), m = !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(v) ? 'Use small letters, numbers and single hyphens, like my-project.' : S.projects.some(p => p.id === v) ? 'You already have a project with this name.' : ''; er.hidden = !m; er.textContent = m; $('#nm', d).setAttribute('aria-invalid', !!m); if (m) $('#nm', d).focus(); return !m; },
    read: d => [$('#nm', d).value, $('[name=col]:checked', d).value], done([id, c]) { S.projects.unshift(P(id, c, 'running', 'Local', '1.4 MB', 'a few seconds', null)); logIt(`You created ${id}`, 'project.create', 'plus'); location.hash = `#/p/${id}/overview`; toast(`${id} is running`); } }); },
  snippet(e) { S.snippet = e.dataset.v; draw(); }, reveal() { S.reveal = !S.reveal; draw(); },
  sqltab(e) { S.sqlTab = e.dataset.v; draw(); }, write() { S.write = !S.write; draw(); }, run() { S.ran = true; draw(); },
  table(e) { S.sql = `SELECT *\nFROM ${e.dataset.v}\nLIMIT 20;`; S.ran = false; draw(); $('#sql').focus(); },
  pick(e) { S.pick = +e.dataset.v; draw(); },
  newmig() { dialog('New migration', `<div class="field"><label for="mn">What does it change?</label><input class="input" id="mn" placeholder="add servings" autocomplete="off"></div><div class="field"><label for="ms">SQL</label><textarea class="input code" id="ms" rows="6" style="padding:12px" spellcheck="false"></textarea></div><p class="small soft">This only adds the file. You will review it before it runs.</p>`, 'Add migration', { done() { toast('Migration added'); } }); },
  apply() { const p = project(), n = S.migrations.filter(m => m.s === 'Pending'); dialog(`Apply ${n.length} migration to ${p.id}?`, `<pre class="codebox" style="white-space:pre-wrap">${esc(n.map(m => m.sql).join('\n\n'))}</pre>${copyFirst}`, 'Apply migration', { done() { n.forEach(m => { m.s = 'Applied'; m.t = 'just now'; }); logIt(`You applied ${n[0].f} to ${p.id}`, 'migration.apply', 'migrations'); draw(); toast('Migration applied'); } }); },
  rollback() { const m = S.migrations.find(x => x.s === 'Applied'); dialog(`Roll back ${m.f}?`, `<p>This undoes the change and can remove data stored in the columns it added.</p>${copyFirst}`, 'Roll back', { danger: 1, done() { m.s = 'Pending'; draw(); toast('Migration rolled back'); } }); },
  savecopy() { const p = project(); p.copies.unshift({ n: `${p.id}-now.zip`, t: 'Just now', s: p.size, how: 'Saved by you' }); p.backup = 'Just now'; draw(); toast('Copy saved on the server'); },
  sched() { const p = project(); p.schedule = $('#sched').value; p.keep = Math.max(1, +$('#keep').value || 3); draw(); toast(p.schedule === 'Off' ? 'Automatic backups are off' : 'Schedule saved'); },
  restore(e) { const p = project(), c = p.copies[+e.dataset.v]; dialog('Restore this copy?', `<p>${p.id} will go back to how it was: <span class="strong">${c.t}</span>. Anything saved since then will be replaced.</p>${copyFirst}${typeName(p.id)}`, 'Restore copy', { danger: 1, match: p.id, done: () => toast(`${p.id} restored`) }); },
  logf(e) { S.logFilter = e.dataset.v; draw(); }, pause() { S.paused = !S.paused; draw(); }, clear() { S.cleared = true; draw(); },
  clone() { const p = project(); dialog(`Clone ${p.id}`, `<p>Makes a separate project with the same records, files and tables. Changes in one do not affect the other.</p><div class="field"><label for="cn">Name for the new project</label><input class="input" id="cn" value="${p.id}-copy"></div>`, 'Clone project', { done: () => toast('Project cloned') }); },
  upgrade() { const p = project(); dialog('Change PocketBase version', `<div class="field"><label for="ver">Version</label><select class="select" id="ver"><option>Choose a version</option></select></div><p>${p.id} will restart and be unreachable for a few seconds.</p>${copyFirst}${typeName(p.id)}`, 'Change version', { match: p.id, done: () => toast('Version changed') }); },
  auto() { const p = project(); p.auto = !p.auto; draw(); toast(p.auto ? 'Automigrations on' : 'Automigrations off'); },
  delete() { const p = project(); dialog(`Delete ${p.id}?`, `<p>The database, its files and its saved copies on this server will be gone. Download a copy first if you might need it.</p>${typeName(p.id)}`, 'Delete project', { danger: 1, match: p.id, done() { S.projects = S.projects.filter(x => x !== p); logIt(`You deleted ${p.id}`, 'project.delete', 'trash'); location.hash = '#/projects'; toast(`${p.id} deleted`); } }); },
};
function draw(moved) {
  const id = document.activeElement?.id, { parts } = route(), p = project();
  let h; if (parts[0] === 'p' && p && V[parts[2] || 'overview']) h = V[parts[2] || 'overview'](p); else h = (V[['setup', 'signin', 'account', 'audit'].includes(parts[0]) ? parts[0] : 'projects'])();
  $('#app').innerHTML = h;
  const t = parts[0] === 'p' && p ? `${(SECTIONS.find(s => s[0] === parts[2]) || SECTIONS[0])[1]}, ${p.id}` : $('h1')?.textContent; document.title = `${t} | ${APP_NAME}`;
  if (moved) { scrollTo(0, 0); $('h1')?.focus({ preventScroll: true }); } else if (id) document.getElementById(id)?.focus({ preventScroll: true });
}
document.addEventListener('click', async e => {
  const c = e.target.closest('[data-copy]'), a = e.target.closest('[data-act]');
  if (c) { try { await navigator.clipboard.writeText(c.dataset.copy); toast('Copied'); } catch { toast('Copying is blocked here. Select the text instead.'); } }
  if (a) { if (a.dataset.act === 'skip') e.preventDefault(); A[a.dataset.act]?.(a); }
});
document.addEventListener('input', e => { if (e.target.id === 'sql') S.sql = e.target.value; if (e.target.id === 'logq') { const n = e.target.selectionStart; S.logText = e.target.value; draw(); $('#logq').setSelectionRange(n, n); } });
document.addEventListener('change', e => { if (e.target.name === 'col' && !e.target.closest('dialog')) { const v = e.target.value; project().color = v; draw(); $(`input[value=${v}]`).focus(); toast('Color changed'); } });
document.addEventListener('submit', e => { const f = e.target.dataset.form; if (!f) return; e.preventDefault(); const er = $('.error', e.target), v = i => $(i, e.target)?.value || ''; const m = !v('#e').includes('@') ? 'Enter your email address.' : f === 'setup' && v('#pw').length < 12 ? 'Use at least 12 characters for the password.' : f === 'setup' && v('#pw') !== v('#pw2') ? 'The two passwords are different.' : !v('#pw') ? 'Enter your password.' : ''; er.hidden = !m; er.textContent = m; if (!m) location.hash = f === 'setup' ? '#/projects?empty' : '#/projects'; });
document.addEventListener('keydown', e => { if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); if (!$('dialog[open]') && !$('.gate')) finder(); } if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && e.target.id === 'sql') A.run(); if (e.key === 'Escape' && document.body.classList.contains('menu-open')) A.menu(); });
addEventListener('hashchange', () => { document.body.classList.remove('menu-open'); Object.assign(S, { write: false, ran: false, reveal: false, cleared: false, logText: '', logFilter: 'All' }); draw(true); });
draw();
