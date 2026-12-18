# myOpenBase redesign kit

Databases without the drama.

Start with the prototype. Double-click `prototype/index.html` and click around. It needs no server.

| Folder | What is inside |
| :-- | :-- |
| `brand/` | Brand and graphic identity, as a PDF and its editable HTML |
| `prototype/` | Every screen, clickable, in light and dark, desktop and phone |
| `screens/` | Pictures of the screens: 25 light, 8 dark, 10 phone |
| `specs/ux-review.md` | What is wrong today and what changed |
| `specs/screens.md` | How each screen behaves, and what to confirm with the backend |
| `specs/components.md` | The component list |
| `specs/design-rules.md` | Short rules for developers and coding agents |
| `tokens/` | Colors, type, space and radii as CSS, JSON and a Tailwind 4 theme |
| `logo/` | SVG and PNG logos, with and without the slogan, app icon, favicon |
| `icons/` | 43 interface icons and 3 status shapes |
| `fonts/` | The three fonts as web files, with their licenses |

## Suggested order

1. Fix the four problems at the top of `specs/ux-review.md`. They are small and independent of the redesign.
2. Add `fonts/` and `tokens/tokens.css`, then the favicon and logo.
3. Build the shared frame: sidebar, switcher and finder.
4. Build Projects and Overview, then Connect and Backups.
5. Finish with SQL, Migrations, Logs, Settings, Account and Audit log.

## Good to know

- `tokens.css` expects `fonts/` beside the `tokens/` folder. Change the paths at the top if yours differ.
- The prototype is a reference for look and behavior, not production code. Its projects, queries and passwords are invented, apart from the writin-table name and figures taken from your screenshots.
- To try special screens, add `#/setup`, `#/signin` or `#/projects?empty` to the address.
- The product name is the `APP_NAME` line in `prototype/app.js`. The logo files that include the written name are separate drawings.

## The product name

The product is myOpenBase. In code it is `myopenbase`. PocketBase stays wherever it means the engine, such as `new PocketBase()`, `VITE_POCKETBASE_URL` and "Open PocketBase admin".

Cookie and browser storage names sign you out or reset the theme once if they change. The label in the authenticator app only changes for a new setup. The server folder, the data path (`data/projects`), service names and domains are separate from the visible name. Save a copy of every project first, and stop the databases before moving any of them.
