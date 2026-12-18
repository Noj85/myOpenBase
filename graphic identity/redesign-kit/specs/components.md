# Components

The styles are in `prototype/app.css`. It is plain CSS, so each class can become one component in your framework. Markup to copy is in `prototype/app.js`.

| Component | Class | Versions | Notes |
| :-- | :-- | :-- | :-- |
| Button | `.btn` | `-primary` `-danger` `-plain` `-icon` `-block` | 44 px tall. One primary per screen. Use `<button>` for actions and `<a>` for pages |
| Status | `.status` | `-running` `-stopped` `-problem` | Always shape and word |
| Tag | `.tag` | `-ok` `-wait` `-bad` | Short facts. Never clickable |
| Note | `.note` | `-caution` `-danger` `-ok` | A bold first line, then one sentence |
| Field | `.field` | `.input` `.select` | The label is always visible. Errors go below in `.error` |
| Switch | `.switch` | `aria-checked` | Takes effect at once, with no Save button |
| Panel | `.panel` | `-danger` | Groups one subject. Do not put a panel inside a panel |
| Pocket | `.pocket` | `data-status` | Projects only. Set `--pocket` to a project color |
| Overview block | `.hero` | `data-status` | The same idea at full width |
| List item | `.item` | `.plain` | Rows are separated by space, never lines |
| Choice group | `.tabs` | `aria-pressed` | Two to four choices |
| Editor | `.editor` | `data-write="true"` | The orange edge means it can change data |
| Code with copy | `.codewrap` | | The button moves below the code on phones |
| Steps | `.steps` | | Only for a real sequence |
| Dialog | `dialog` | `.finder` | Native element, so Escape and focus work by themselves |
| Message | `.toast` | | 2.6 seconds, announced to screen readers. Never for errors |

## Keyboard and screen readers

- The focus ring is 3 px and shows for keyboard use only (`:focus-visible`).
- On a page change, move focus to the page title. On a change within a page, leave it where it was.
- A dialog returns focus to the button that opened it.
- Every color pair in the tokens was calculated: at least 4.5 to 1 for text, 3 to 1 for outlines and project colors, in both themes.

## Theme

With no setting, the app follows the computer. The theme button sets `data-theme="light"` or `"dark"` on `<html>`. Save that choice, and apply it before the first paint so the page does not flash.
