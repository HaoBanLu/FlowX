import { expect, test } from '@playwright/test'

const routes = [
  '/dashboard',
  '/distribution/customers',
  '/distribution/customer-links',
  '/distribution/channels',
  '/distribution/links',
  '/distribution/domains',
  '/distribution/retain',
  '/distribution/jobs',
  '/distribution/reports',
  '/distribution/clicks',
  '/distribution/exports',
  '/risk/events',
  '/risk/lists',
  '/system/users',
  '/system/telegram',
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
  // Password hashing is deliberately slow; a busy machine can exceed the default 5s expect timeout.
  await expect(page).toHaveURL(/dashboard/, { timeout: 60_000 })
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

test('browser storage never holds the access token', async ({ page }) => {
  const stored = await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))
  expect(stored).not.toContain('flowx_access_token')
  expect(stored).not.toMatch(/eyJ[\w-]+\.[\w-]+\.[\w-]+/)
})

test('mixed layout switches side menu by top menu and can fall back to side layout', async ({
  page,
  isMobile
}) => {
  test.skip(isMobile, 'phones always use the drawer menu')
  await page.goto('/dashboard')
  const topMenu = page.locator('.top-menu')
  await expect(topMenu).toBeVisible()
  await expect(page.locator('.sidebar')).toHaveCount(0)

  await topMenu.getByText('流量转发').click()
  await expect(page).toHaveURL(/\/distribution\//)
  await expect(page.locator('.sidebar')).toContainText('客户')
  await expect(page.locator('.sidebar')).not.toContainText('广告主')

  await page.getByRole('button', { name: '切换布局' }).click()
  await expect(topMenu).toHaveCount(0)
  await expect(page.locator('.sidebar')).toContainText('流量转发')
  await page.reload()
  await expect(page.locator('.top-menu')).toHaveCount(0)
  await page.getByRole('button', { name: '切换布局' }).click()
  await expect(page.locator('.top-menu')).toBeVisible()
})

test('view tabs keep page state until the tab is refreshed', async ({ page }) => {
  await page.goto('/distribution/customers')
  const nameFilter = page.locator('.page-main .el-form-item').filter({ hasText: '名称' }).locator('input')
  await nameFilter.fill('keepalive-check')
  await page.locator('.view-tab').filter({ hasText: '工作台' }).click()
  await expect(page).toHaveURL(/dashboard/)
  await page.locator('.view-tab').filter({ hasText: '客户' }).click()
  await expect(nameFilter).toHaveValue('keepalive-check')

  await page.getByRole('button', { name: '标签页操作' }).click()
  await page.getByRole('menuitem', { name: '刷新当前' }).click()
  await expect(nameFilter).toHaveValue('')
})

test('drawers close when the mask is clicked', async ({ page }) => {
  await page.goto('/distribution/customers')
  await page.getByRole('button', { name: '新增客户' }).click()
  const drawer = page.locator('.el-drawer').filter({ hasText: '新增客户' })
  await expect(drawer).toBeVisible()
  await page.locator('.el-overlay').click({ position: { x: 8, y: 8 } })
  await expect(drawer).toBeHidden()
})

test('channel row opens promo links with channel_id in the URL', async ({ page }) => {
  await page.goto('/distribution/channels')
  const promoLink = page.getByRole('button', { name: '推广链接' }).first()
  if (!(await promoLink.isVisible())) return
  await promoLink.click()
  await expect(page).toHaveURL(/\/distribution\/links(\?.*)?channel_id=/)
})

test('dashboard overflow metric opens filtered visit list', async ({ page }) => {
  await page.goto('/dashboard')
  await page.locator('.metric-card').filter({ hasText: '溢出打开' }).click()
  await expect(page).toHaveURL(/\/distribution\/clicks\?.*overflow=1/)
})

test('legacy data routes redirect into distribution pages', async ({ page }) => {
  await page.goto('/data/reports')
  await expect(page).toHaveURL(/\/distribution\/reports/)
  await page.goto('/data/clicks')
  await expect(page).toHaveURL(/\/distribution\/clicks/)
})

test('responsive shell has no page-level horizontal overflow', async ({ page, isMobile }) => {
  await page.goto('/dashboard')
  const noOverflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
  expect(noOverflow).toBeTruthy()
  if (isMobile) {
    await page.getByRole('button', { name: '切换菜单' }).click()
    await expect(page.locator('.mobile-mask')).toBeVisible()
    await expect(page.locator('.top-menu')).toHaveCount(0)
    await expect(page.locator('.sidebar.open')).toContainText('系统管理')
  }
})
