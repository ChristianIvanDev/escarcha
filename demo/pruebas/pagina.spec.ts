import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

async function abrir(page: Page) {
  const fallas: string[] = [];
  page.on('pageerror', (e) => fallas.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') fallas.push(m.text()); });
  await page.addInitScript(() => localStorage.setItem('escarcha:descargo:v1', 'si'));
  await page.goto('./');
  await expect(page.getByRole('button', { name: 'Otro viaje' })).toBeEnabled({ timeout: 20_000 });
  return fallas;
}
const minutos = async (page: Page) => { const [h, m] = (await page.locator('#hora').textContent())!.split(':'); return Number(h) * 60 + Number(m); };

test('pide aceptar el descargo y no gasta el viaje mientras tanto', async ({ page }) => {
  await page.goto('./');
  const aviso = page.getByRole('dialog');
  await expect(aviso).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(aviso).toBeVisible();
  await expect(aviso.getByRole('button')).toBeDisabled();
  await expect(page.locator('#cargando')).toBeHidden({ timeout: 20_000 });
  await page.waitForTimeout(600);
  expect(await minutos(page)).toBe(5);
  await aviso.getByRole('checkbox').check();
  await aviso.getByRole('button', { name: 'Aceptar y continuar' }).click();
  await expect(aviso).toBeHidden();
  await expect.poll(() => minutos(page)).toBeGreaterThan(10);
  await page.reload();
  await expect(page.getByRole('dialog')).toBeHidden();
});

test('sin señal la oficina duda, y al volver sabe lo mismo que el contenedor', async ({ page }) => {
  test.slow();
  const fallas = await abrir(page);
  await page.getByRole('button', { name: 'Otro viaje' }).click();
  await page.getByRole('switch', { name: 'Señal' }).click();
  await page.getByRole('switch', { name: 'Frío' }).click();
  await expect(page.locator('#sabe')).toHaveText(/^Entre 0 min y/, { timeout: 15_000 });
  await expect(page.locator('#verdad')).toHaveText(/^\d/, { timeout: 15_000 });
  await expect(page.locator('#comun')).toHaveText('«Todo en orden», y se equivoca.');
  await expect(page.locator('#avisos li')).toContainText(['No hay lecturas desde las']);
  await page.getByRole('switch', { name: 'Señal' }).click();
  await expect(page.locator('#guardado')).toHaveText('La caja no tiene nada pendiente.', { timeout: 15_000 });
  await page.getByRole('button', { name: 'Pausar' }).click();
  expect(await page.locator('#sabe').textContent()).toBe(await page.locator('#verdad').textContent());
  await expect(page.locator('#avisos li').first()).toContainText('arriba de la máxima');
  expect(fallas).toEqual([]);
});

test('apretar Escape mientras carga no se salta el descargo', async ({ page }) => {
  await page.route('**/escarcha.wasm', async (ruta) => { await new Promise((s) => setTimeout(s, 700)); await ruta.continue(); });
  await page.goto('./');
  await expect(page.getByRole('dialog')).toBeVisible();
  while (await page.locator('#cargando').isVisible()) await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  await expect(page.getByRole('dialog')).toBeVisible();
  expect(await minutos(page)).toBe(5);
});

test('pausar detiene el viaje y los interruptores se usan con teclado', async ({ page }) => {
  await abrir(page);
  await page.getByRole('button', { name: 'Pausar' }).click();
  const hora = await minutos(page);
  await page.waitForTimeout(500);
  expect(await minutos(page)).toBe(hora);
  const senal = page.getByRole('switch', { name: 'Señal' });
  await senal.focus();
  await page.keyboard.press('Space');
  await expect(senal).toHaveAttribute('aria-checked', 'false');
  await expect.poll(() => minutos(page)).toBeGreaterThan(hora);
});

test('con movimiento reducido espera a que tú empieces', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await abrir(page);
  await page.waitForTimeout(500);
  expect(await minutos(page)).toBe(5);
  await page.getByRole('button', { name: 'Seguir' }).click();
  await expect.poll(() => minutos(page)).toBeGreaterThan(5);
});

for (const colorScheme of ['light', 'dark'] as const) {
  test(`sin fallas de accesibilidad ni desborde (${colorScheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await abrir(page);
    for (const ancho of [320, 390, 768, 1280]) {
      await page.setViewportSize({ width: ancho, height: 800 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `a ${ancho}`).toBeLessThanOrEqual(0);
    }
    const { violations } = await new AxeBuilder({ page }).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(', ')}`)).toEqual([]);
  });
}
