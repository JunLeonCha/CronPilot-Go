import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

const runtimeErrors = new WeakMap<Page, string[]>()
test.beforeEach(({ page }) => {
  const errors: string[] = []
  runtimeErrors.set(page, errors)
  page.on('pageerror', (error) => errors.push(error.message))
})
test.afterEach(({ page }) => {
  expect.soft(runtimeErrors.get(page), 'Aucune erreur JavaScript dans le navigateur').toEqual([])
})

test('planifier, exécuter, investiguer et suspendre une tâche dans le véritable backend', async ({
  page,
}) => {
  const name = `Contrôle E2E ${Date.now()}`
  await page.goto('/')
  await page.getByRole('button', { name: 'Essayer' }).click()
  await page.getByRole('button', { name: 'Se connecter', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Vue d’ensemble', exact: true })).toBeVisible()
  await expect(page.getByText('Espace de démonstration', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Tâches planifiées' }).click()
  await page.getByRole('button', { name: 'Nouvelle tâche', exact: true }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Nom de la tâche').fill(name)
  await dialog.getByLabel('URL de l’endpoint').fill('https://demo.cronpilot.test/health')
  await dialog.getByRole('button', { name: 'Créer la tâche', exact: true }).click()
  await expect(dialog).not.toBeVisible()
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toBeVisible()
  await row.getByRole('button', { name: `Exécuter ${name}`, exact: true }).click()
  await page.getByRole('button', { name: 'Historique', exact: true }).click()
  const execution = page.getByRole('row').filter({ hasText: name }).first()
  await expect(async () => {
    await page.getByRole('button', { name: 'Actualiser les données' }).click()
    await expect(execution).toContainText('Réussie')
  }).toPass({ timeout: 20000, intervals: [1500, 2500] })
  await execution.getByRole('button', { name: new RegExp(`Détails de ${name}`) }).click()
  await expect(dialog.getByText('Tentative 1', { exact: true })).toBeVisible()
  await expect(dialog.getByText('HTTP 200', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Fermer', exact: true }).last().click()
  await page.getByRole('button', { name: 'Tâches planifiées' }).click()
  await row.getByRole('button', { name: `Mettre en pause ${name}`, exact: true }).click()
  await expect(row).toContainText('En pause')
  await expect(row.getByRole('button', { name: `Exécuter ${name}`, exact: true })).toBeDisabled()
  await row.getByRole('button', { name: `Modifier ${name}`, exact: true }).click()
  await dialog.getByLabel('URL de l’endpoint').fill('https://127.0.0.1/secret')
  await dialog.getByRole('button', { name: 'Enregistrer les modifications' }).click()
  await expect(
    dialog.getByText(
      'Le domaine de l’URL doit correspondre exactement à la destination sélectionnée.',
    ),
  ).toBeVisible()
  await dialog.getByRole('button', { name: 'Annuler', exact: true }).click()
  await row.getByRole('button', { name: `Supprimer ${name}`, exact: true }).click()
  await dialog.getByRole('button', { name: 'Supprimer la tâche', exact: true }).click()
  await expect(row).not.toBeVisible()
})

test('isole un nouvel espace et présente les erreurs de domaine privé sans fuite', async ({
  page,
}) => {
  const email = `e2e-${Date.now()}@example.test`
  await page.goto('/')
  await page.getByRole('button', { name: 'Créer un espace', exact: true }).click()
  await page.getByLabel('Nom de votre espace').fill('Espace E2E privé')
  await page.getByLabel('Adresse e-mail').fill(email)
  await page.getByLabel('Mot de passe', { exact: true }).fill('Test-E2E-Password-2026!')
  await page.getByRole('button', { name: 'Créer mon espace', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Vue d’ensemble', exact: true })).toBeVisible()
  await expect(page.getByText('Votre historique commence ici', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Tâches planifiées' }).click()
  await expect(
    page.getByText('Votre prochaine routine commence ici', { exact: true }),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Destinations', exact: true }).click()
  await page.getByRole('button', { name: 'Ajouter une destination', exact: true }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Nom de domaine', { exact: true }).fill('localhost')
  await dialog.getByRole('button', { name: 'Créer le challenge', exact: true }).click()
  await expect(dialog.getByRole('alert')).toBeVisible()
  await dialog.getByLabel('Nom de domaine', { exact: true }).fill('api.example.org')
  await dialog.getByRole('button', { name: 'Créer le challenge', exact: true }).click()
  await expect(dialog).not.toBeVisible()
  await expect(page.getByRole('heading', { name: 'api.example.org', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Vérifier le domaine', exact: true }).click()
  await expect(page.getByText('_cronpilot.api.example.org', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Fichier HTTPS', exact: true }).click()
  await expect(
    page.getByText('https://api.example.org/.well-known/cronpilot-verification', { exact: true }),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Se déconnecter', exact: true }).click()
  await expect(
    page.getByRole('heading', { name: 'Heureux de vous revoir.', exact: true }),
  ).toBeVisible()
})

test('reste utilisable sur mobile sans débordement horizontal', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await page.getByRole('button', { name: 'Essayer' }).click()
  await page.getByRole('button', { name: 'Se connecter', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Vue d’ensemble', exact: true })).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Ouvrir la navigation', exact: true }),
  ).toBeVisible()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBeTruthy()
  await page.getByRole('button', { name: 'Ouvrir la navigation', exact: true }).click()
  await page.getByRole('button', { name: 'Destinations', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Destinations', exact: true })).toBeVisible()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBeTruthy()
  await page.getByRole('button', { name: 'Ajouter une destination', exact: true }).first().click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await expect(page.getByLabel('Nom de domaine', { exact: true })).toBeFocused()
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBeTruthy()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).not.toBeVisible()
})
