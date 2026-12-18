# Screen by screen

Open `prototype/index.html` next to this file. Screen images are in `screens/`, and the numbers match.

## Frame, on every page after sign-in

- Sidebar, 268 px. Logo, then the project switcher and its seven sections, then All projects, Audit log, Account and theme.
- The switcher and ⌘K open the same finder. It lists projects and, inside a project, its sections. Arrow keys move and Enter opens.
- Content is left aligned, 1,120 px at most.
- Open PocketBase admin is always at the top right inside a project, and opens a new tab. Tables are still edited there.
- Below 861 px the sidebar becomes a drawer. Find and the admin link become icon buttons with screen reader labels.

| Screen | Image | What to build |
| :-- | :-- | :-- |
| Setup | 01 | Shown once. Email, password, password again. Errors appear above the button |
| Sign in | 02 | The slogan sits under the title. Add the six-digit code as a second step when the authenticator is on |
| Projects, empty | 03 | One action |
| Projects | 04 | Problems are counted in the line under the title. Only a stopped card has a button |
| New project | 05 | Check the name before closing. Open the new project's Overview afterwards |
| Overview | 06 to 09 | Four versions: running, new, stopped, needs attention. "Next for this project" hides finished items, and the whole block disappears when nothing is left |
| Connect | 10, 11 | The local address warning shows when the host is localhost. A second warning shows when the database is stopped |
| SQL | 12, 13 | Keep the current code editor and color it with the tokens. ⌘Enter runs. Write mode turns off when you leave the page |
| Migrations | 14 to 16 | Applied files are read only. Roll back shows on the newest applied file only |
| Backups | 17 to 19 | Restore needs the project name typed |
| Logs | 20, 21 | Newest first. Clear view clears the screen only, not the file |
| Settings | 22 | Project, version, automigrations, delete, in that order |
| Account | 23 | Once the authenticator is on, replace that block with "Authenticator is on" and a quiet button to turn it off |
| Audit log | 24 | Grouped by day |
| Find | 25 | |
| Phone menu | mobile/26 | |

## States every screen needs

| State | Rule |
| :-- | :-- |
| Loading | Nothing for 300 ms, then pale blocks in the shape of the content. No spinners on whole pages |
| Starting or stopping | Disable the button and change its label to Starting or Stopping. Move the tab only when the server confirms |
| Empty | Say what will be here and give the one action that fills it |
| Server error | A red note above the content: what failed, then what to do. Keep whatever the person typed |
| SQL error | Show the database's own message in mono under the editor |
| Panel cannot reach the server | A note across the top of the content. Keep the last known data visible and mark its time |

Only the empty, stopped and problem states are drawn in the prototype. The others are described here.

## When to ask for confirmation

| Action | Step |
| :-- | :-- |
| Start, restart, save a copy | None. Show a short message when done |
| Stop, apply migration, clone | Dialog that states the consequence |
| Roll back | Red button, copy saved first by default |
| Restore, change version, delete | Type the project name |

## Check with the backend

The screenshots do not confirm that these exist. Build them, or drop them from the design.

1. A color saved on each project.
2. "Needs attention": detecting that a database stopped by itself, and how often.
3. The Local and Live tags. The app shows DEV today. Use whatever values it already has.
4. Last backup time in the project list.
5. "Save a copy first" before applying, rolling back, restoring or changing version.
6. Whether "copies to keep" counts copies you saved yourself. The prototype says it counts automatic copies only.
7. Whether deleting a project also deletes its saved copies. The dialog says it does.
8. Friendly log sentences. Map the known lines, such as "Server started at", and show every other line exactly as it comes.
9. The exact schedule options. Every day and Every week are placeholders.
