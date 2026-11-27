import { expect, test } from '@playwright/test'

test.beforeEach(async ({ page, request }) => {
  await request.post('/v1/consent', { data: { text_version: 'draft-1' } })
  await page.addInitScript(() => localStorage.setItem('sr:guide:u1', '1'))
})

// FUN-1: Back used to change only the address bar and leave the Teach screen up.
test('Back from Teach asks first, then returns to Today; Cancel stays', async ({ page }) => {
  await page.goto('/invite#demo')
  await page.getByRole('button', { name: /^Start / }).first().click()
  await expect(page.getByLabel('Your explanation')).toBeVisible()
  await expect(page).toHaveURL(/#\/teach$/)
  await page.getByLabel('Your explanation').fill('Half-written words')

  page.once('dialog', (d) => d.dismiss())
  await page.goBack()
  await expect(page.getByLabel('Your explanation')).toHaveValue('Half-written words')
  await expect(page).toHaveURL(/#\/teach$/)

  page.once('dialog', (d) => d.accept())
  await page.goBack()
  await expect(page.getByLabel('Your explanation')).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
})
