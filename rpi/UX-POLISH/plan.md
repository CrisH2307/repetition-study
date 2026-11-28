# UX-POLISH plan (issue #172)

Polish only. No new features, no learning-gain claims, corrections stay after the attempt.

1. Wake-up: retry the first request quietly for up to 90 s, say "Waking up the server" after 2 s, and end on a calm card with Try again. (`App.tsx`)
2. Plain-words errors in `call()`: no answer, 502-504 and other failures each get their own sentence. (`api.ts`, function only; types unchanged)
3. Try again on Today and Week load errors.
4. CSS: help text 10 px to 13 px, one-row phone top bar, report date gets weight, no side-tab border, AddTopic in a card, remove duplicate rules.
5. Copy: "Schedule" and "Notes" without colons, tab title "Space Repetition".
6. Tests: unit test for Try again and the 502 text; mock e2e selector for "Schedule".
