# Design: "Buddy"

You teach a classmate. The AI student is drawn as a person, and one big thing leads each screen.

- Pink page, plum ink, big round white shapes. No outlines around surfaces, no shadows.
- The next topic, the question to answer and the new review date are the biggest things on their screens.
- The drawn face (`web/src/Face.tsx`) is decoration. The words "AI student" always stand next to a question.
- Status colours are used only for check results, errors and deleting the account.

All values live as CSS variables at the top of `web/src/style.css`. Use the variables, never raw colours.
The landing page (`site/style.css`) has its own copy of the same values.

## Tokens

### Type

| Use | Stack | Variable |
|---|---|---|
| Everything | `"National Park", system-ui, -apple-system, "Segoe UI", sans-serif` | `--ui` |
| LaTeX input | `ui-monospace, "SF Mono", Menlo, monospace` at 16 px | `--mono` |

National Park Regular and Bold are in `web/src/fonts/` (Latin and Vietnamese letters, about 57 KB together, SIL Open Font License, licence text next to them). `site/build.sh` copies the same files for the landing page.
Body text is 18 px, small text 16 px, tab labels 14 px. Nothing is smaller than 13 px. The LaTeX input stays at 16 px, because iOS zooms the page for smaller inputs.

### Colour (light)

| Name | Value | Use |
|---|---|---|
| `--page` | `#ffb3cf` | page background, current tab |
| `--surface` | `#ffffff` | rows, cards, fields, the AI student's questions |
| `--light` | `#ffe3ed` | the student's own words, quotes, second buttons, folded forms |
| `--sky` | `#bfe4ff` | study hours, the weekday on the new date, small tags |
| `--ink` | `#3a0b2e` | text, main buttons, tabs, the date box, focus ring |
| `--ink-press` | `#5c1a4b` | hover and pressed |
| `--soft` | `#6d3a5e` | the "AI student" name, example text |
| `--edge` | `#96607f` | borders of controls (3:1 on white) |
| `--on-ink-soft` | `#f3c4d8` | the old date on the plum box |
| `--ok` / `--warn` / `--bad` / `--none` | `#0b6b3a` / `#8a5a00` / `#a3200f` / `#4b5565` | check results only, always with an icon and a word |

There is no dark set yet.

### Space, shape, motion

- Page padding is 16 on a phone and 32 from 860 px. Gaps between shapes are 12 to 14.
- Radius 30 for big shapes, 18 for fields and quotes. Buttons are full pills.
- Presses and hovers: 150 ms ease-out.
- One special moment: on the report the old date is struck through, then the new date rises in.
- While the server wakes, a bar slides.
- All motion is off under `prefers-reduced-motion`.

## Parts

- **Tabs** (`.tabs`): a floating plum bar at the bottom on phones and tablets, a plum side panel with the app name from 860 px. The current tab is pink. Sign out is in Settings.
- **Rows** (`.rows`): a list where each row is its own white shape.
- **Result label** (`.label`): a round icon, the word and the colour.
- **Buttons**: filled plum for the main action, `.plain` (pale) for the second, `.text` (underlined) for the least important.
- **Speech bubbles** (`.say`, `.me`): the AI student in white on the left with the face, your words in pale pink on the right.
- **Composer** (`.composer`): a white sheet pinned to the bottom with the preview, the LaTeX input and Send.
- **Quote** (`blockquote`): pale pink.
- **Banner and error** (`.banner`, `.error`): white for "not checked", red for errors.
- **Choice** (`.seg`): three equal buttons. Real radio buttons underneath.
- **Meter** (`progress`): a thick bar on the sky blue box.

## Screens

- **Before sign-in**: the face, the name, one line about the app and the state message.
- **Today**: the headline is the minutes and the number of topics. The first topic is a large card with the only filled Start. From 860 px study time, first steps and the weekly question move to a second column.
- **Teach**: full screen, no tabs. The newest question is large, with the face under it (phone) or beside it (computer). Earlier questions are small. Before the first question the app's hint has no speech bubble, because the AI student did not say it.
- **Self-grade**: one idea per shape with Right, Not sure, Wrong. "Show my results" is pinned at the bottom.
- **Teach with the phone keyboard open**: the screen shrinks to the space above the keyboard. The question scrolls on its own, and the text being typed and Send stay in view. Under 340 px of space the help line is hidden. Under 220 px (phone held sideways) the question and the writing box sit side by side and the title bar with Finish is hidden until the keyboard closes; under 100 px the formula preview is hidden too.
- **Report**: the plum box with the new date first, then the guess line, then one shape per result. From 860 px the quote stands beside the correction.
- **Course**: Topics, Notes, Mistakes, with a sticky switch of in-page links. New topic, CSV import, Share key ideas and Add notes each fold into a `details.fold`.
- **Page check**: the current page button and Mark Ready are filled plum.
- **Week**: hours per course, then seven days. Today is the plum one.
- **Settings**: Your data, Sign out, Delete my account.
- **Shared**: topics as rows, "Instructor approved" as a sky blue tag.

## Rules

- Formulas: KaTeX renders both HTML and MathML, so screen readers get the maths. Long display formulas scroll inside themselves, never the page.
- Every control is at least 44 px tall and has a visible 4 px focus ring.
- Text contrast is at least 4.5:1, controls 3:1. Colour is never the only cue.
- Only the newest question from the AI student is announced to screen readers.
- Every screen works at 320 px wide.
- No inline scripts, no outside fonts (ours is served from our own site), no CDNs (the site's security headers block them).
- Copy is plain and short. No em dashes. No claims about learning gains.

## Screenshots

Before and after pictures of a redesign go in the PR body, not in the repo. They use the built-in mock data only.
To take them: run `npm run dev -- --port 15180` in `web/`, then `SHOTS=after node e2e/shots.ts`. The pictures land in `web/test-results/shots/`, which git ignores.
