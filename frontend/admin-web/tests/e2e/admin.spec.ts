import { expect, test } from '@playwright/test'

const routes = [
  '/dashboard',
  '/alliance/advertisers',
  '/alliance/channels',
  '/alliance/offers',
  '/alliance/destinations',
  '/alliance/postbacks',
  '/distribution/links',
  '/distribution/smart-links',
  '/distribution/rules',
  '/distribution/jobs',
  '/distribution/domains',
  '/data/reports',
  '/data/clicks',
  '/data/conversions',
  '/data/exports',
  '/risk/events',
  '/risk/lists',
  '/system/users',
  '/system/backups',
  '/system/privacy',
  '/system/audit',
  '/system/status'
]

test.beforeEach(async ({ page }) => {
  await page.goto('/login')
  await page.getByPlaceholder('用户名').fill(process.env.FLOWX_E2E_USERNAME || 'admin')
  await page
    .getByPlaceholder('密码')
    .fill(process.env.FLOWX_E2E_PASSWORD || 'replace-with-strong-local-password')
  await page.getByRole('button', { name: '登录' }).click()
  await expect(page).toHaveURL(/dashboard/)
})

test('all authorized routes render without page exceptions', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  for (const route of routes) {
    await page.goto(route)
    await expect(page.locator('.page-main')).toBeVisible()
    await expect(page).not.toHaveURL(/403|login/)
  }
  expect(errors).toEqual([])
})

test('responsive shell has no page-level horizontal overflow', async ({ page, isMobile }) => {
  await page.goto('/dashboard')
  const noOverflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
  expect(noOverflow).toBeTruthy()
  if (isMobile) {
    await page.getByRole('button', { name: '切换菜单' }).click()
    await expect(page.locator('.mobile-mask')).toBeVisible()
  }
})
