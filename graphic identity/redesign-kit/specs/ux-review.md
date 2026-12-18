# What changed and why

Based on the 11 screenshots of the current app. Setup and sign-in were not in the set, so those two screens come from the written description.

## Fix these first, even before the redesign

| Where | Problem | Fix |
| :-- | :-- | :-- |
| New project, Download database, Run, Apply pending | Dark text on dark green. Contrast is 2.7 to 1, and 4.5 is the minimum. In the dark theme it is pale text on mint, at 1.6 to 1. Connect an app is correct, so the real buttons are probably missing the text color that the link version has. | Set the text color on the button itself |
| Projects, Account, Audit log | No navigation at all. The only way out is the browser's back button. | Use the same sidebar on every page |
| Connect | Says the address works "from any app, on any host", but it is a `localhost` address. | Warn when the address is local |
| Every page except Overview | The header shows DEV but not whether the database is running. | Status under the project name, always visible |

## What the redesign changes

| Today | New |
| :-- | :-- |
| Four equal boxes for status, uptime, version and disk | One sentence: "writin-table is running", with the facts below it |
| Five buttons in a row, two of them green | Restart and Stop. Download moves to Backups, Connect becomes a next step |
| An empty project gives no direction | "Next for this project" lists only what is still undone |
| Content stretches across a 2,294 px window | Content stops at 1,120 px |
| Sections have no title | Every section has a title and one line that says what it is for |
| Connect is sixth of seven and shows five equal blocks | Connect is second and has three numbered steps. The superuser account sits apart, with its warning |
| SQL has a small Write mode checkbox | A switch. The editor gets an orange edge and the button becomes "Run and change data" |
| SQL mixes eight system tables with yours | Your tables first, system tables folded |
| Migrations open on an empty editor with Apply pending active | An empty state with one action. Apply appears only when something is pending |
| Applying runs straight away | A review dialog shows the SQL and offers to save a copy first |
| "Automigrate off" looks like plain text | A switch in Settings with a plain explanation |
| Backups shows a restore confirmation field with nothing to restore | Restore is a button on each copy. The confirmation lives in its dialog |
| Clone project sits in the Upgrade PocketBase box | Clone moves to the Project box |
| Logs are raw output in a black block | Time, level and message, with an Errors filter. Raw text remains the fallback |
| `project.create writin-table writin-table` | "You created writin-table", with the raw event in small type |
| The active section is almost invisible in the dark theme | The same filled marker in both themes |

## The main idea

With many databases, the costly mistake is working in the wrong one. So each project has a color that follows you from the list to the sidebar, and the name is repeated in every dialog that can do damage.
