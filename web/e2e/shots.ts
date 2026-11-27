// Not a test: walks every screen on the mock API and saves screenshots for a design PR.
// Run: SHOTS=before node e2e/shots.ts  (needs `npm run dev -- --port 15180`)
import { chromium, type Page } from '@playwright/test'

// Pictures go to the ignored test-results folder. Attach them to the PR, do not commit them.
const out = `test-results/shots/${process.env.SHOTS ?? 'after'}`
const base = 'http://localhost:15180'

// Grow the window to the whole page first, so bars pinned to the bottom sit at the bottom of the picture.
async function snap(p: Page, name: string) {
  await p.waitForTimeout(800)
  const size = p.viewportSize()!
  const h = await p.evaluate(() => document.documentElement.scrollHeight)
  await p.setViewportSize({ width: size.width, height: Math.max(size.height, h) })
  await p.screenshot({ path: `${out}-${name}.png` })
  await p.setViewportSize(size)
}

const b = await chromium.launch()
for (const [w, tag] of [[375, 'phone'], [1100, 'desktop']] as const) {
  const p = await (await b.newContext({ viewport: { width: w, height: 800 } })).newPage()
  // Slow first answer, like a sleeping API host
  let first = true
  await p.route('**/v1/me', async (r) => { if (first) { first = false; await new Promise((s) => setTimeout(s, 4500)) } await r.continue() })
  await p.goto(`${base}/invite#demo`)
  await p.waitForTimeout(3500); await snap(p, `${tag}-wake`)
  await p.waitForTimeout(1500)
  if (await p.getByRole('button', { name: 'I agree' }).isVisible()) { await snap(p, `${tag}-consent`); await p.getByRole('button', { name: 'I agree' }).click() }
  await p.getByRole('button', { name: /^Start/ }).first().waitFor(); await snap(p, `${tag}-today`)
  await p.goto(`${base}/#/week`); await p.getByText('Hours per course').waitFor(); await snap(p, `${tag}-week`)
  await p.goto(`${base}/#/courses`); await p.getByRole('heading', { name: 'Courses' }).waitFor(); await snap(p, `${tag}-courses`)
  await p.getByRole('link', { name: 'Fixture course' }).click(); await p.getByText('Mistakes').first().waitFor(); await snap(p, `${tag}-course`)
  if (tag === 'phone') {
    await p.locator('summary', { hasText: 'Add notes' }).click()
    await p.getByLabel('Title').fill('Week 1 notes')
    await p.getByLabel('Notes', { exact: true }).fill('The minimum has rate $a+b$.\n\nX finishes first with chance a / (a + b).')
    await p.getByRole('button', { name: 'Add notes' }).click()
  }
  await p.getByRole('link', { name: 'Check pages' }).first().click(); await p.getByText(/Page 1:/).waitFor(); await snap(p, `${tag}-pagecheck`)
  await p.goto(`${base}/#/course/00000000-0000-0000-0000-0000000000s1`)
  await p.getByRole('button', { name: 'Start Exponential races' }).click()
  await p.getByLabel('Your explanation').fill('The minimum has rate $a-b$.'); await snap(p, `${tag}-teach`)
  await p.getByRole('button', { name: 'Send', exact: true }).click()
  await p.getByLabel('Your explanation').fill('It is the rate of the first one to finish: $\\min(X, Y)$.')
  await p.getByRole('button', { name: 'Send', exact: true }).click({ timeout: 15000 })
  await p.getByLabel('Your explanation').fill('So the mean wait is $\\frac{1}{a+b}$.')
  await p.getByRole('button', { name: 'Finish', exact: true }).waitFor(); await snap(p, `${tag}-thread`)
  await p.getByRole('button', { name: 'Finish', exact: true }).click({ timeout: 15000 })
  await p.getByRole('radio').first().waitFor(); await snap(p, `${tag}-grade`)
  await p.getByRole('button', { name: 'Show my results' }).click()
  await p.getByRole('heading', { name: 'Your results' }).waitFor(); await snap(p, `${tag}-report`)
  await p.goto(`${base}/#/shared/demo`); await p.reload(); await p.getByText('Shared course').waitFor(); await snap(p, `${tag}-shared`)
  await p.goto(`${base}/#/settings`); await p.getByRole('heading', { name: 'Settings' }).waitFor(); await snap(p, `${tag}-settings`)
  // API down for good
  const q = await (await b.newContext({ viewport: { width: w, height: 800 } })).newPage()
  await q.route('**/v1/**', (r) => r.fulfill({ status: 500, body: '' }))
  await q.goto(base); await q.waitForTimeout(1000); await snap(q, `${tag}-down`)
}
await b.close()
