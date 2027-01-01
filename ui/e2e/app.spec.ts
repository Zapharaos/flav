import { readFile } from 'node:fs/promises';
import { expect, Page, test } from '@playwright/test';

const admin = { email: 'admin', password: 'admin' };

/** The database is kept between runs: names must not repeat. */
const unique = (name: string) => `${name} ${Date.now()}`;

async function fillLogin(page: Page, password: string, email = admin.email): Promise<void> {
  await page.getByLabel('Email address').fill(email);
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

async function login(page: Page): Promise<void> {
  await page.goto('/login');
  await fillLogin(page, admin.password);
  await expect(page).toHaveURL(/\/app\//);
}

test('shows the public home page to signed-out visitors only', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Your recipes');
  await page.getByRole('link', { name: 'Sign in', exact: true }).click();
  await fillLogin(page, admin.password);
  await expect(page).toHaveURL(/\/app\//);
  await page.goto('/');
  await expect(page).toHaveURL(/\/app\/dashboard/);
});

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

test('keeps the session out of reach of the page, until the sign-out', async ({ page, context }) => {
  await page.addInitScript(() => localStorage.setItem('flav_token', 'old')); // left by an older version
  const answered = page.waitForResponse((r) => r.url().endsWith('/auth/token'));
  await login(page);
  expect(await (await answered).json()).toEqual({});
  const session = (await context.cookies()).find((c) => c.name === 'flav_session')!;
  expect(session).toMatchObject({ httpOnly: true, sameSite: 'Strict' });
  expect(await page.evaluate(() => document.cookie + JSON.stringify(localStorage))).not.toMatch(/eyJ|flav_token|flav_session/);

  await page.goto('/app/profile/account');
  await page.reload();
  const signOut = page.getByRole('main').getByRole('button', { name: 'Sign out' });
  await page.route('**/me/logout', (route) => route.abort());
  await signOut.click();
  await expect(page.getByRole('alert').filter({ hasText: 'Something went wrong' })).toBeVisible(); // still signed in, and told so
  await page.unroute('**/me/logout');
  await signOut.click();
  await expect(page).toHaveURL(/\/login/);
  expect((await context.cookies()).map((c) => c.name)).not.toContain('flav_session');
  const reused = await page.request.get('/api/v1/user/me', { headers: { Cookie: `flav_session=${session.value}` } });
  expect(reused.status()).toBe(401);

  await login(page);
  await page.keyboard.press('Control+k');
  await page.keyboard.type('sign out');
  await page.getByRole('dialog').getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login/);
  expect((await context.cookies()).map((c) => c.name)).not.toContain('flav_session');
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

test('keeps a recipe being written until it is saved', async ({ page }) => {
  const title = unique('Half-written pie');
  await login(page);
  const field = page.getByLabel('Title', { exact: true });
  const back = page.getByText('Your unsaved changes are back.');
  await page.goto('/app/recipes/new');
  await field.fill(title);
  await page.getByRole('textbox', { name: 'Ingredient', exact: true }).fill('Pear');
  await expect(page.getByText('Changes kept on this device')).toBeVisible();

  await page.reload();
  await expect(back).toBeVisible();
  await expect(field).toHaveValue(title);
  await expect(page.getByRole('textbox', { name: 'Ingredient', exact: true })).toHaveValue('Pear');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/app\/recipes\/[0-9a-f-]{36}$/);
  const url = page.url();
  const recipe = await (await page.request.get(`/api/v1/user/recipes/${url.split('/').pop()}`)).json();
  expect(recipe.status).toBe('published');

  await page.goto('/app/recipes/new'); // saved: nothing left to bring back
  await expect(field).toHaveValue('');
  await expect(back).toHaveCount(0);

  await page.goto(`${url}/edit`);
  await expect(field).toHaveValue(title);
  await field.fill('Another title');
  await page.getByRole('link', { name: 'Back' }).click(); // leaves without a question
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await page.goto(`${url}/edit`);
  await expect(back).toBeVisible();
  await expect(field).toHaveValue('Another title');
  await page.getByRole('button', { name: 'Cancel', exact: true }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: 'Discard the changes' }).click();
  await expect(page).toHaveURL(url);
  await page.goto(`${url}/edit`);
  await expect(field).toHaveValue(title);
  await expect(back).toHaveCount(0);
});

test('plays a video without putting the session in its address', async ({ page }) => {
  const title = unique('Filmed pie');
  await login(page);
  await page.goto('/app/recipes/new');
  await page.getByLabel('Title', { exact: true }).fill(title);
  const webm = 'GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAIxEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHGTbuMU6uEElTDZ1OsggEiTbuMU6uEHFO7a1OsggIb7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmoCrXsYMPQkBNgIRMYXZmV0GETGF2ZkSJiECPQAAAAAAAFlSua9euAQAAAAAAAE7XgQFzxYgAAAAAAAAAAZyBACK1nIN1bmSIgQCGhVZfVlA4g4EBI+ODhAvrwgDgkLCBELqBEJqBAlWwhFW5gQFV7oEA7AEAAAAAAAACAAASVMNn0HNzzWPAi2PFiAAAAAAAAAABZ8iYRaOHRU5DT0RFUkSHi0xhdmMgbGlidnB4Z8ihRaOIRFVSQVRJT05Eh5MwMDowMDowMS4wMDAwMDAwMDAAH0O2dUCe54EAo72BAACA8AIAnQEqEAAQAABHCIWFiIWEiAICAnWqA/gD+gINTRgA/v1u8//jmTcwxP+Obf/xYTwOKMj/8VEAo5WBAMgAsQEABRCsABgAGFgv9AAIAACjlYEBkACxAQAFEKwAGAAYWC/0AAgAAKOVgQJYALEBAAUQrAAYABhYL/QACAAAo5WBAyAAsQEABRCsABgAGFgv9AAIAAAcU7trkbuPs4EAt4r3gQHxggF38IED';
  await page.locator('input[type="file"][accept*="video"]').setInputFiles({ name: 'pie.webm', mimeType: 'video/webm', buffer: Buffer.from(webm, 'base64') });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('heading', { name: title })).toBeVisible();

  const video = page.locator('video');
  await expect.poll(() => video.evaluate((v: HTMLVideoElement) => v.duration)).toBeCloseTo(1, 0);
  expect(await video.getAttribute('src')).toMatch(/\/api\/v1\/videos\?ticket=[A-Z0-9]+$/);
});

test('imports a recipe from a link, then exports it', async ({ page }) => {
  const title = unique('Lemon tart');
  // The backend refuses local addresses, so its answer is simulated: no test depends on another site
  await page.route('**/api/v1/user/recipes/import', (route) =>
    route.fulfill({
      json: {
        recipe: { title, servings: 6, proteinG: 4, ingredients: [{ name: 'Lemon', quantity: 3 }], steps: [{ instruction: 'Bake' }] },
        cover: 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
        coverMimeType: 'image/png',
      },
    }),
  );
  await login(page);
  await page.goto('/app/recipes/new');
  await page.getByLabel('Title', { exact: true }).fill('Typed before');
  await page.getByLabel('Recipe page address').fill('https://example.com/tart');
  await page.getByLabel('Recipe page address').press('Enter');
  await page.getByRole('alertdialog').getByRole('button', { name: 'Import' }).click();
  await expect(page.getByLabel('Title', { exact: true })).toHaveValue(title);

  const uploaded = page.waitForResponse((r) => r.url().endsWith('/images') && r.request().method() === 'POST');
  // The extension tells security tools this is a photo, "private" keeps it out of shared caches
  const shown = page.waitForResponse((r) => /\/images\/[0-9a-f-]{36}\.jpg(\?|$)/.test(r.url()));
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  expect((await uploaded).ok()).toBeTruthy();
  expect((await shown).ok()).toBeTruthy();
  expect((await shown).headers()['cache-control']).toContain('private');
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: /3\s+Lemon/ })).toBeVisible();

  await page.goto('/app/profile/account');
  await page.getByRole('button', { name: 'Export' }).click();
  const download = page.waitForEvent('download');
  await page.getByRole('dialog').getByRole('button', { name: 'Download' }).click();
  const zip = await readFile(await (await download).path());
  expect(zip.subarray(0, 2).toString()).toBe('PK');
  expect(zip.includes('Lemon')).toBeTruthy(); // file names are not compressed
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

test('chooses the families that see a wish or a recipe', async ({ page }) => {
  const label = unique('Curry');
  const [home, parents] = [unique('Home'), unique('Parents')];
  await login(page);
  const request = page.request; // shares the session of the page
  const families: string[] = [];
  for (const name of [home, parents]) {
    families.push((await (await request.post('/api/v1/user/families', { data: { name } })).json()).id);
  }

  try {
    // Parents get the recipes by default, not the planning
    await page.goto(`/app/family/${families[1]}`);
    const saving = page.waitForResponse((r) => r.url().endsWith('/share-defaults'));
    await page.getByRole('switch', { name: 'Menus, shopping lists and wishes' }).click();
    expect((await saving).status()).toBe(204);

    await page.goto('/app/wishes');
    await page.getByRole('button', { name: 'Add a wish' }).first().click();
    const picker = page.getByRole('dialog', { name: 'Add a wish' });
    // Once open, the dialog moves the focus to its search: typing before that would lose the Enter below
    await expect(picker.getByPlaceholder('Search a recipe…')).toBeFocused();
    await expect(picker.getByRole('button', { name: home })).toHaveAttribute('aria-pressed', 'true');
    await expect(picker.getByRole('button', { name: parents })).toHaveAttribute('aria-pressed', 'false');

    await picker.getByRole('button', { name: 'Free text' }).click();
    await picker.getByPlaceholder('e.g. Bread, wine…').fill(label);
    const saved = page.waitForResponse((r) => r.url().endsWith('/wishes') && r.request().method() === 'POST');
    await page.keyboard.press('Enter');
    const wish = await (await saved).json();
    const shares = await request.get(`/api/v1/user/wishes/${wish.id}/family-shares`);
    expect(await shares.json()).toContain(families[0]);
    expect(await shares.json()).not.toContain(families[1]);
    await request.delete(`/api/v1/user/wishes/${wish.id}`);

    // Same chips in the share dialog, where each click is saved at once
    const recipe = await (await request.post('/api/v1/user/recipes', { data: { title: label, status: 'published' } })).json();
    await page.goto(`/app/recipes/${recipe.id}`);
    await page.getByRole('button', { name: 'Sharing', exact: true }).first().click();
    const parentsChip = page.getByRole('dialog').getByRole('button', { name: parents });
    await expect(parentsChip).toHaveAttribute('aria-pressed', 'true');
    await parentsChip.click();
    await expect(parentsChip).toHaveAttribute('aria-pressed', 'false');
    const recipeShares = await request.get(`/api/v1/user/recipes/${recipe.id}/family-shares`);
    expect(await recipeShares.json()).not.toContain(families[1]);
    await request.delete(`/api/v1/user/recipes/${recipe.id}`);
  } finally {
    // The database is kept between runs: leftover families would pile up in every selector
    for (const id of families) await request.delete(`/api/v1/user/families/${id}`);
  }
});

test('offers to share the existing recipes when joining a family', async ({ page, request }) => {
  const guest = { email: `guest-${Date.now()}@example.com`, password: 'guest-password' };
  const family = unique('Home');
  const registered = await request.post('/api/v1/auth/register', {
    data: { email: guest.email, firstName: 'Lea', lastName: 'Guest', password: guest.password, confirmation: guest.password },
  });
  expect(registered.status()).toBe(201);

  await page.goto('/login');
  await fillLogin(page, guest.password, guest.email);
  await expect(page).toHaveURL(/\/app\//);
  const recipes: string[] = [];
  for (const title of ['Tart', 'Crème brûlée']) {
    recipes.push((await (await page.request.post('/api/v1/user/recipes', { data: { title, status: 'published' } })).json()).id);
  }

  const login = await request.post('/api/v1/auth/token', { data: admin });
  const asAdmin = { Authorization: `Bearer ${(await login.json()).token}` };
  const { id } = await (await request.post('/api/v1/user/families', { headers: asAdmin, data: { name: family } })).json();
  try {
    await request.post(`/api/v1/user/families/${id}/invitations`, { headers: asAdmin, data: { email: guest.email } });
    await page.goto('/app/notifications');
    await page.getByRole('button', { name: 'Accept' }).click();

    const question = page.getByRole('dialog', { name: `Share your recipes with ${family}?` });
    await expect(question).toContainText('You have 2 recipes.');
    const shares = async (recipe: string) =>
      (await page.request.get(`/api/v1/user/recipes/${recipe}/family-shares`)).json();
    expect(await shares(recipes[0])).toEqual([]);

    // Everything is ticked at first; the search ignores accents and keeps the ticks it hides
    await question.getByRole('button', { name: 'Choose…' }).click();
    await question.getByPlaceholder('Search a recipe…').fill('creme');
    await question.getByRole('checkbox', { name: 'Crème brûlée' }).uncheck();
    await question.getByRole('button', { name: 'Share 1 recipe' }).click();
    await expect(page.getByText('Recipes shared with the family.')).toBeVisible();
    await expect(page).toHaveURL(/\/app\/family/);
    expect(await shares(recipes[0])).toEqual([id]);
    expect(await shares(recipes[1])).toEqual([]);

    // The recipe of a relative is read-only: making a version of it is the way to change it.
    const tart = `Admin tart ${id}`;
    const original = await (
      await request.post('/api/v1/user/recipes', { headers: asAdmin, data: { title: tart, status: 'published', familyIds: [id] } })
    ).json();
    await page.goto(`/app/recipes/${original.id}`);
    await page.getByRole('button', { name: 'Actions', exact: true }).first().click();
    await expect(page.getByRole('menuitem', { name: 'Edit' })).toHaveCount(0);
    await page.getByText('Make my version', { exact: true }).click();
    await page.getByRole('button', { name: 'Create my version' }).click();
    await expect(page).toHaveURL(/\/app\/recipes\/[^/]+\/edit/);
    await page.goto(page.url().replace('/edit', ''));
    await page.getByRole('link', { name: tart }).click();
    await expect(page).toHaveURL(new RegExp(original.id));
    await expect(page.getByRole('main').getByRole('link', { name: 'Lea Guest' })).toBeVisible();
    await request.delete(`/api/v1/user/recipes/${original.id}`, { headers: asAdmin });
  } finally {
    await request.delete(`/api/v1/user/families/${id}`, { headers: asAdmin });
    for (const recipe of recipes) await page.request.delete(`/api/v1/user/recipes/${recipe}`);
  }
});

test('publishes the drafts shared with a new family', async ({ page, request }) => {
  const guest = { email: `founder-${Date.now()}@example.com`, password: 'guest-password' };
  await request.post('/api/v1/auth/register', {
    data: { email: guest.email, firstName: 'Zoe', lastName: 'Guest', password: guest.password, confirmation: guest.password },
  });
  await page.goto('/login');
  await fillLogin(page, guest.password, guest.email);
  await expect(page).toHaveURL(/\/app\//);
  const { id } = await (await page.request.post('/api/v1/user/recipes', { data: { title: 'Secret stew', status: 'draft' } })).json();
  const family = unique('Nest');

  await page.goto('/app/family');
  await page.getByRole('button', { name: 'Create a family' }).first().click();
  await page.getByRole('dialog').getByRole('textbox').fill(family);
  await page.keyboard.press('Enter');
  const question = page.getByRole('dialog', { name: `Share your recipes with ${family}?` });
  await expect(question.getByRole('checkbox', { name: 'Also publish 1 draft' })).toBeChecked();
  await question.getByRole('button', { name: 'Share all' }).click();
  await expect(page.getByText('Recipes shared with the family.')).toBeVisible();

  const recipe = await (await page.request.get(`/api/v1/user/recipes/${id}`)).json();
  expect(recipe.status).toBe('published');
  const families = await (await page.request.get('/api/v1/user/families')).json();
  const shares = await page.request.get(`/api/v1/user/recipes/${id}/family-shares`);
  expect(await shares.json()).toEqual([families[0].id]);

  // Offered again later, for the recipes still in draft at the time
  await page.goto(`/app/family/${families[0].id}`);
  await page.getByRole('button', { name: 'Share my recipes…' }).click();
  await expect(question).toBeVisible();
  await expect(question.getByRole('checkbox')).toHaveCount(0);
  await page.request.delete(`/api/v1/user/families/${families[0].id}`);
});

test('drags recipes and meals in a menu', async ({ page }) => {
  const title = unique('Dragged curry');
  await login(page);
  await page.request.post('/api/v1/user/recipes', { data: { title, status: 'published', course: 'main' } });
  const plan = await (await page.request.post('/api/v1/user/meal-plans', { data: { name: unique('Week') } })).json();
  const entry = async () =>
    (await (await page.request.get(`/api/v1/user/meal-plans/${plan.id}`)).json()).entries[0];

  await page.goto(`/app/meal-plans/${plan.id}`);
  const shelf = page.getByRole('region', { name: 'Your recipes' });
  await shelf.getByPlaceholder('Search a recipe…').fill(title);
  const days = page.getByRole('main').locator('ol > li');
  const saved = () => page.waitForResponse((r) => r.url().includes('/entries') && r.ok());

  const suggested = page.waitForResponse((r) => r.url().includes('/recipes/suggestions') && r.url().includes(plan.id));
  await shelf.getByRole('button', { name: 'Suggestions' }).click();
  expect((await suggested).ok()).toBeTruthy();

  let response = saved();
  await shelf.getByTitle(title, { exact: true }).dragTo(days.nth(1));
  await response;
  await expect(days.nth(1).getByRole('link', { name: title })).toBeVisible();
  expect(new Date((await entry()).scheduledAt).getHours()).toBe(19);

  // Grabbed by its link, as people do; the time is kept
  response = saved();
  await days.nth(1).getByRole('link', { name: title }).dragTo(days.nth(4));
  await response;
  await expect(days.nth(4).getByRole('link', { name: title })).toBeVisible();
  await expect(days.nth(1).getByRole('link', { name: title })).toHaveCount(0);
  const moved = new Date((await entry()).scheduledAt);
  expect([moved.getDay(), moved.getHours()]).toEqual([5, 19]);
  await page.request.delete(`/api/v1/user/meal-plans/${plan.id}`);
});

test('filters the recipes with a chip', async ({ page }) => {
  await login(page);
  await page.goto('/app/recipes');
  const chip = page.getByRole('button', { name: 'Dessert', exact: true });
  const filtered = page.waitForRequest((r) => r.url().includes('course=dessert'));
  await chip.click();
  await filtered;
  await expect(chip).toHaveAttribute('aria-pressed', 'true');
  await chip.click();
  await expect(chip).toHaveAttribute('aria-pressed', 'false');
});

test('filters on one kind of meal at a time', async ({ page }) => {
  await login(page);
  await page.goto('/app/recipes');
  const chip = (name: string) => page.getByRole('button', { name, exact: true });
  await chip('Meat').click();
  const filtered = page.waitForRequest((r) => r.url().includes('diet=fish') && r.url().includes('maxTotalTime=15'));
  await chip('Fish').click();
  await chip('15 min max').click();
  await filtered;
  await expect(chip('Meat')).toHaveAttribute('aria-pressed', 'false');
  await expect(chip('Main')).toHaveCount(0);
});

test('adds a recipe to a shopping list from the list', async ({ page }) => {
  await login(page);
  const title = unique('Listed soup');
  const recipe = await page.request.post('/api/v1/user/recipes', {
    data: { title, servings: 2, ingredients: [{ name: 'Leek', quantity: 2 }] },
  });
  expect(recipe.ok()).toBeTruthy();
  const created = await page.request.post('/api/v1/user/shopping-lists', { data: { name: unique('Groceries') } });
  const list = await created.json();
  await page.goto(`/app/shopping-lists/${list.id}`);
  await page.getByRole('button', { name: 'Add a menu' }).click();
  await expect(page.getByRole('dialog', { name: 'Add a menu' })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Add a recipe' }).click();
  const dialog = page.getByRole('dialog', { name: 'Add a recipe' });
  await dialog.getByPlaceholder(/search/i).fill(title);
  await dialog.getByText(title).first().click();
  await expect(page.getByText('Leek').first()).toBeVisible();
  await page.request.delete(`/api/v1/user/shopping-lists/${list.id}`);
});
