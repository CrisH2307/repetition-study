# Design: "Working paper"

The screen is a sheet of working paper. The student is doing a task, so the look is quiet and exact, not decorated.

- Interface text is a quiet sans.
- The student's own words, the AI student's questions, quotes and corrections are set in a serif that sits well next to formulas.
- One ink colour is used for actions.
- Status colours are used only for check results.
- The change of the review date on the report is the one highlight in the app.

All values live as CSS variables at the top of `web/src/style.css`. Use the variables, never raw values.

## Tokens

### Type

| Use | Stack | Variable |
|---|---|---|
| Interface | `system-ui, -apple-system, "Segoe UI", sans-serif` | `--ui` |
| Content (explanations, questions, quotes, corrections) | `Charter, "Bitstream Charter", "Sitka Text", Cambria, Georgia, serif` | `--serif` |
| LaTeX input | `ui-monospace, "SF Mono", Menlo, monospace` at 16 px | `--mono` |

No font files are loaded. Sizes: 13, 15, 17 (body), 20, 26, 32. Line height 1.5 for body, 1.2 for headings.
Nothing is smaller than 13 px. The LaTeX input stays at 16 px, because iOS zooms the page for smaller inputs.

### Colour (light)

| Name | Value | Use |
|---|---|---|
| `--paper` | `#f7f5ef` | page background |
| `--surface` | `#ffffff` | rows, cards, fields |
| `--quiet` | `#efece3` | neutral banner |
| `--ink` | `#1c2030` | text |
| `--soft` | `#555d70` | secondary text |
| `--rule` | `#d9d6cc` | lines between rows, card borders |
| `--edge` | `#7d8494` | borders of controls (3:1 on white) |
| `--action` | `#2b3a8c` | buttons, links, current tab, focus ring |
| `--action-press` | `#1f2b6b` | hover and pressed |
| `--tint` | `#e9ebf7` | AI student's questions, the date change, current tab |
| `--tint-soft` | `#454d78` | secondary text on the tint |
| `--ok` / `--warn` / `--bad` / `--none` | `#0b6b3a` / `#8a5a00` / `#a3200f` / `#4b5565` | check results only, always with an icon and a word |

There is no dark set yet.

### Space, shape, motion

- Space: 4, 8, 12, 16, 24, 32, 48. Page padding is 16 on a phone and 24 from 700 px. The column is 680 px wide.
- Radius 6. Borders 1 px. No shadows. No thick side stripes.
- Presses and hovers: 150 ms ease-out.
- One special moment: on the report the old date is struck through, then the new date fades up over 250 ms.
- While the server wakes, a thin bar slides.
- All motion is off under `prefers-reduced-motion`.

## Parts

- **Tabs** (`.tabs`): a bottom bar on phones (Today, Courses, Week, Settings), 56 px tall, with safe-area padding, an icon and a label. From 700 px it is a top bar with the app name. The current tab is ink blue. Sign out is in Settings.
- **Rows** (`.rows`): a list where all rows share one surface with a rule between them. Each row has a name, one meta line and one action on the right. Prefer rows to separate cards.
- **Chip** (`.chip`, `.label`): Teach or Recall, and the result labels.
- **Buttons**: filled ink blue for the main action, `.plain` (outlined) for the second, `.text` (underlined) for the least important. One filled button per view where possible.
- **Composer** (`.composer`): preview, LaTeX input and Send in one box, pinned to the bottom.
- **Quote block** (`blockquote`): serif, soft ink, the page under it.
- **Banner** (`.banner`, `.error`): neutral for "waking" and "not checked", red for errors.
- **Segmented choice** (`.seg`): three equal choices in one control. Real radio buttons underneath.
- **Meter** (`progress`): a thin 6 px bar.

## Screens (F8 and F9)

- **Before sign-in**: one centred column with the name, one line about the app and the state message.
- **Today**: the headline is the minutes and the number of topics. The queue comes first, grouped by course. Only the first topic has a filled Start. Study time, first steps and the weekly question come after the queue.
- **Teach**: full screen, no tabs. The top bar has the topic, the timer and Finish, away from Send. The thread keeps every earlier point and question. Your points are on the right in plain serif. The AI student's questions are on the left on the tint.
- **Self-grade**: one idea per row with Right, Not sure, Wrong. "Show my results" is pinned at the bottom.
- **Report**: the date change first, then the guess line, then one row per result with the chip, what you said, the correction and the quote. "I think this check is wrong" is a text button.

Done in F9:

- **Course**: three sections in order, Topics, Notes, Mistakes, with a sticky switch of in-page links under the title. Topics and notes are `.rows`. New topic, CSV import, Share key ideas and Add notes each fold into a `details.fold` inside their section. Mistakes are stacked rows at every width (name and result chip, what you said, the quote, the page link), so there is no table and no sideways scroll.
- **Page check**: page buttons are all outlined, the current one has the tint, so Mark Ready is the one filled button. The preview is set in the serif.
- **Week**: hours per course as meters first, then seven day rows in one `.rows` surface. Today has the tint and a Today chip. Each planned day shows its total minutes. An empty day is one soft line.
- **Settings**: one `.rows` surface in the order Your data, Sign out, Delete my account.
- **Today leftovers**: First steps is a numbered three-item list with a text button "Got it" that removes it.
- **Shared**: topics as rows, "Instructor approved" as a neutral chip (status colours are for check results only).

## Rules

- Formulas: KaTeX renders both HTML and MathML, so screen readers get the maths. Long display formulas scroll inside themselves, never the page.
- Every control is at least 44 px tall and has a visible 3 px focus ring.
- Text contrast is at least 4.5:1, controls 3:1. Colour is never the only cue.
- Only the newest question from the AI student is announced to screen readers.
- Every screen works at 320 px wide.
- No inline scripts, no outside fonts, no CDNs (the site's security headers block them).
- Copy is plain and short. No em dashes. No claims about learning gains.

## Screenshots

Before and after pictures of a redesign go in the PR body, not in the repo. They use the built-in mock data only.
To take them: run `npm run dev -- --port 15180` in `web/`, then `SHOTS=after node e2e/shots.ts`. The pictures land in `web/test-results/shots/`, which git ignores.
