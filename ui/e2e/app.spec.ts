import { expect, Page, test } from '@playwright/test';

const admin = { email: 'admin', password: 'admin' };

/** The database is kept between runs: names must not repeat. */
const unique = (name: string) => `${name} ${Date.now()}`;

async function fillLogin(page: Page, password: string): Promise<void> {
  await page.getByLabel('Email address').fill(admin.email);
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

async function login(page: Page): Promise<void> {
  await page.goto('/login');
  await fillLogin(page, admin.password);
  await expect(page).toHaveURL(/\/app\//);
}

test('logs in, without contacting another site', async ({ page, baseURL }) => {
  const external: string[] = [];
  page.on('request', (r) => {
    if (r.url().startsWith('http') && !r.url().startsWith(baseURL!)) external.push(r.url());
  });

  await page.goto('/app/recipes');
  await expect(page).toHaveURL(/\/login/);
  await fillLogin(page, 'wrong-password');
  await expect(page.getByRole('alert').first()).toContainText('Invalid email address or password');
  await fillLogin(page, admin.password);
  await expect(page).toHaveURL(/\/app\//);

  const fonts = await page.evaluate(async () => {
    await document.fonts.ready;
    return [...document.fonts].filter((f) => f.status === 'loaded').map((f) => f.family.replaceAll('"', ''));
  });
  expect(fonts).toContain('Inter Variable');
  expect(external).toEqual([]);
});

test('creates a recipe', async ({ page }) => {
  const title = unique('Apple pie');
  await login(page);
  await page.goto('/app/recipes/new'); // opens with one empty ingredient and one empty step

  await page.getByLabel('Title', { exact: true }).fill(title);
  await page.getByRole('textbox', { name: 'Ingredient', exact: true }).fill('Apple');
  await page.getByRole('spinbutton', { name: 'Quantity' }).fill('4');
  await page.getByRole('textbox', { name: 'Instruction' }).fill('Slice the apples');
  await page.getByRole('button', { name: 'Save', exact: true }).click();

  await expect(page).toHaveURL(/\/app\/recipes\/[0-9a-f-]{36}$/);
  await page.reload(); // what was saved, not what was typed
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: /4\s+Apple/ })).toBeVisible();
  await expect(page.getByText('Slice the apples')).toBeVisible();
});

test('goes from a menu to a shopping list', async ({ page, request }) => {
  const title = unique('Tomato soup');
  const ingredient = unique('Tomato');
  const { token } = await (await request.post('/api/v1/auth/token', { data: admin })).json();
  const created = await request.post('/api/v1/user/recipes', {
    headers: { Authorization: `Bearer ${token}` },
    data: { title, status: 'published', servings: 4, ingredients: [{ name: ingredient, quantity: 800, unit: 'g' }] },
  });
  expect(created.ok()).toBeTruthy();

  await login(page);
  await page.goto('/app/meal-plans?all=1');
  await page.getByRole('button', { name: 'New menu' }).first().click();
  await expect(page).toHaveURL(/\/app\/meal-plans\/[0-9a-f-]{36}$/);

  await page.getByRole('button', { name: 'Add a recipe' }).first().click();
  const picker = page.getByRole('dialog', { name: 'Add a recipe' });
  await picker.getByPlaceholder('Search a recipe…').fill(title);
  await picker.getByRole('button', { name: title }).click();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('link', { name: title })).toBeVisible();

  await page.getByRole('button', { name: 'Add to shopping list' }).first().click();
  await expect(page).toHaveURL(/\/app\/shopping-lists\/[0-9a-f-]{36}$/);
  const line = page.getByRole('listitem').filter({ hasText: ingredient });
  await expect(line).toContainText('800');
  const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' || r.request().method() === 'PUT');
  await line.getByRole('checkbox').click();
  expect((await saved).ok()).toBeTruthy();
  await page.reload();
  await expect(line.getByRole('checkbox')).toBeChecked();
});
