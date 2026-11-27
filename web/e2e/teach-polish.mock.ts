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
