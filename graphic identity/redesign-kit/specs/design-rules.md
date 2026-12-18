# Design rules for myOpenBase

Give this file to your coding agent. In Cursor, copy it to `.cursor/rules/design.mdc` or add its text to your project rules.

1. Take every color, font, radius and space from `tokens/tokens.css`. Never write a hex value in a component.
2. Use at most one `.btn-primary` on a screen. Set the text color on every button.
3. Show the project name, its color and its status on every page inside a project.
4. Status always has a shape, a word and a color.
5. Project colors identify a project. Never use them for status, buttons or charts.
6. Never draw horizontal divider lines. Separate with space or a change of background.
7. No gradients. Shadows only on dialogs and the phone drawer.
8. Sentence case for all text. No all-capital labels, emoji, exclamation marks or em dashes.
9. Use Gabarito for titles, Atkinson Next for text, and Atkinson Mono for code, addresses and file names only.
10. No text under 14 px. No touch target under 44 px.
11. A button keeps its verb in the dialog, the button and the message that follows.
12. An empty screen says what belongs there and offers one action.
13. Do not show a control that cannot be used yet, unless typing something in the same form enables it.
14. Anything that can lose data needs a dialog that names the project. Restoring, changing version and deleting need the name typed.
15. Show times the way people say them, such as "Today, 8:11 AM". Put the exact time in the `datetime` attribute and the title.
16. Show an unknown log line or error exactly as it came. Never hide it behind a friendly guess.
17. Test each change in light and dark, at 390 px and 1440 px, and with the keyboard alone.
18. The product is myOpenBase: one word, small m even at the start of a sentence, and `myopenbase` in code. The slogan, "Databases without the drama.", appears on sign-in and public pages, never inside the workspace. Write PocketBase only for the engine, its version or its admin. Call each database a project, never a pocket, in the interface.
