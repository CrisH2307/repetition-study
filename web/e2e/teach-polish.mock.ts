import { expect, test } from '@playwright/test'
import { addKeyIdea } from './helpers'

test.beforeEach(async ({ page, request }) => {
  await request.post('/v1/consent', { data: { text_version: 'draft-1' } })
})

// Runs after screens.mock.ts (alphabetical), which leaves a course with a Ready page and topics.
test('phone: course page with Key ideas open does not scroll sideways (FUN-6)', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await page.goto('/invite#demo')
  await page.getByRole('link', { name: 'Courses' }).click()
  await page.getByRole('link', { name: 'Fixture course' }).click()
  for (const s of await page.locator('summary', { hasText: 'Key ideas' }).all()) await s.click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375)
})

test('a topic with no key ideas says so instead of starting (FUN-5); Teach box has focus (FUN-7)', async ({ page, request }) => {
  await page.goto('/invite#demo')
  await page.getByRole('link', { name: 'Courses' }).click()
  await page.getByRole('link', { name: 'Fixture course' }).click()
  await page.locator('summary', { hasText: 'New topic' }).click()
  await page.getByLabel('Topic name').fill('Empty topic')
  await page.getByRole('button', { name: 'Add topic' }).click()
  await page.getByRole('link', { name: 'Today' }).click()
  await page.getByRole('button', { name: 'Start Empty topic' }).click()
  await expect(page.getByRole('link', { name: 'Add a key idea first' })).toBeVisible()
  await expect(page.getByLabel('Your explanation')).toHaveCount(0)

  const course = (await (await request.get('/v1/courses')).json())[0].id
  const card = (await (await request.get(`/v1/courses/${course}/view`)).json()).cards.find((c: { name: string }) => c.name === 'Empty topic')
  await addKeyIdea(request, card.concept_id)
  await page.getByRole('button', { name: 'Start Empty topic' }).click()
  await expect(page.getByLabel('Your explanation')).toBeFocused()
})

test('an 80 letter course name does not scroll the page sideways (#264)', async ({ page }) => {
  const long = 'Donaudampfschiff'.repeat(5)
  await page.route((u) => u.pathname.startsWith('/v1/'), async (r) => {
    const res = await r.fetch()
    if (!(res.headers()['content-type'] ?? '').includes('json')) return r.fulfill({ response: res })
    await r.fulfill({ response: res, body: (await res.text()).replaceAll('Fixture course', long) })
  })
  await page.goto('/invite#demo')
  await page.getByRole('link', { name: 'Courses' }).click()
  await page.getByRole('link', { name: long }).click()
  await expect(page.getByRole('heading', { level: 1, name: long })).toBeVisible()
  const course = new URL(page.url()).hash
  for (const width of [320, 375, 1100]) {
    await page.setViewportSize({ width, height: 800 })
    for (const at of ['#/', '#/week', '#/courses', course]) {
      await page.goto('/' + at)
      await expect(page.getByText(long).first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth), `${at} at ${width}`).toBeLessThanOrEqual(width)
    }
  }
})

// The test browser has no phone keyboard, so this fakes the size a phone reports when one opens. Real Safari was checked by hand.
test('phone: with the keyboard open, the newest question and the writing box are both in view (#264)', async ({ page }) => {
  await page.setViewportSize({ width: 393, height: 660 })
  await page.goto('/invite#demo')
  await page.getByRole('button', { name: 'Start Exponential races' }).click()
  const box = page.getByLabel('Your explanation')
  for (const t of ['The minimum has rate $a-b$.', 'It is the first one to finish.']) {
    await box.fill(t)
    await page.getByRole('button', { name: 'Send', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Finish', exact: true })).toBeEnabled()
  }
  await box.fill('So the mean wait is $\\frac{1}{a+b}$.')
  // About what is left on an iPhone 15, then on an iPhone SE.
  for (const [width, open] of [[393, 390], [375, 290]]) {
    await page.setViewportSize({ width, height: 660 })
    await page.evaluate((h) => {
      Object.defineProperty(window.visualViewport!, 'height', { configurable: true, value: h })
      window.visualViewport!.dispatchEvent(new Event('resize'))
    }, open)
    await expect(page.locator('.teachview.kb')).toBeVisible()
    for (const el of [page.locator('.live .say'), box, page.getByRole('button', { name: 'Send', exact: true })]) {
      await expect.poll(async () => { const b = (await el.boundingBox())!; return b.y >= 0 && b.y + b.height <= open }).toBe(true)
    }
    const q = (await page.locator('.live .say').boundingBox())!, c = (await page.locator('.composer').boundingBox())!, bar = (await page.locator('.teachbar').boundingBox())!
    expect(q.y + 1).toBeGreaterThanOrEqual(bar.y + bar.height)
    expect(q.y + q.height).toBeLessThanOrEqual(c.y + 1)
  }
  // Sideways: with Safari's address bar showing and hidden. Question, box and Send share one row.
  await page.setViewportSize({ width: 852, height: 393 })
  for (const open of [130, 47]) {
    await page.evaluate((h) => {
      Object.defineProperty(window.visualViewport!, 'height', { configurable: true, value: h })
      window.visualViewport!.dispatchEvent(new Event('resize'))
    }, open)
    await expect(page.locator('.teachview.kb.flat')).toBeVisible()
    // A long question may be taller than the space: it starts at the top and scrolls.
    await expect.poll(async () => { const b = (await page.locator('.live .say').boundingBox())!; return b.y > -1 && (b.y < 8 || b.y + b.height <= open + 1) }).toBe(true)
    for (const el of [box, page.getByRole('button', { name: 'Send', exact: true })]) {
      await expect.poll(async () => { const b = (await el.boundingBox())!; return b.y >= 0 && b.y + b.height <= open + 1 }).toBe(true) // + 1: sub-pixel layout
    }
  }
  // Still sideways, 47 px: after a failed send, the message goes by the question, not above the box.
  await page.route('**/turns', (r) => r.fulfill({ status: 500 }))
  await page.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.locator('.talk').getByRole('alert')).toBeVisible()
  await box.focus()
  for (const el of [box, page.getByRole('button', { name: 'Send', exact: true })]) {
    await expect.poll(async () => { const b = (await el.boundingBox())!; return b.y >= 0 && b.y + b.height <= 47 + 1 }).toBe(true)
  }
  await page.evaluate(() => { delete (window.visualViewport as { height?: number }).height; window.visualViewport!.dispatchEvent(new Event('resize')) })
  await expect(page.locator('.teachview.kb')).toHaveCount(0)
  await expect(page.locator('.composer').getByRole('alert')).toBeVisible() // back above the box
})
