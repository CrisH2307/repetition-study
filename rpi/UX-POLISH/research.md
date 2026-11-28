# UX-POLISH research (issue #172)

How: walked every screen on the mock API (`npm run dev`) at 375 px and 1100 px
as a first-time student, ran the impeccable audit checklist and its detector,
and computed WCAG contrast for every text colour pair. Screenshots: `shots/before-*.png`.

Contrast passes AA everywhere (lowest pair: warn text on warn background, 5.35:1).
Touch targets are 44 px. Focus rings are visible. The problems are elsewhere.

## Top 10 problems

1. **P0 First load on a sleeping server.** The API host sleeps and can take about
   a minute to wake. The app showed "Loading..." with no word on why, then a red
   "could not reach the server, refresh the page" error with no retry. (`App.tsx`)
2. **P1 Raw network errors reach the student.** A failed fetch put the browser's
   "Failed to fetch" text on course, upload and share screens. A 502/504 from the
   proxy said "The server said no". (`api.ts` `call`)
3. **P1 Help text is 10 px.** `.note` carries the reasons, hints and the "why" line
   under the new review date. 10 px is hard to read, worst on a phone. (`style.css`)
4. **P1 Phone top bar wastes a row.** At 375 px "Sign out" wraps to its own line as
   a big outlined button, pushing every screen down. (`style.css` `.topbar`)
5. **P2 Today and Week errors have no retry.** They say "refresh the page".
6. **P2 The result that matters has no weight.** On the report, the new review date
   is plain body text in a plain card; the reason under it is 10 px.
7. **P2 Side-tab accent border** on the AI question card (detector finding).
8. **P2 Week page reads like a form.** Headings "Schedule:" and "Note:" end in colons.
9. **P2 Course page: "New topic" floats** between cards with no card of its own.
10. **P3 Small leftovers.** `button.danger` rules are written twice; the tab title
    ("Teach the AI student") does not match the app name.

Not changed: the Mistakes table scrolls sideways on a phone (it works, and cards
would be a bigger change); the weekly feedback question shows on day one (D40 rule).
