import { test, expect } from '../helpers/fixtures';
import { Sel } from '../helpers/selectors';
import { join } from 'path';

test.describe('Settings', () => {
  test('settings page loads with current values', async ({ authedPage, app }) => {
    await authedPage.goto('/settings');
    await expect(authedPage.locator(Sel.pageTitle)).toHaveText('Settings');
    // startApp points OBSIDIAN_EXPORT_DIR at this folder
    await expect(authedPage.locator('#obsidian-export-dir')).toHaveValue(join(app.tmpDir, 'vault'));
    await authedPage.goto('/import');
    await expect(authedPage.locator(Sel.pageTitle)).toHaveText('Import');
    await expect(authedPage.locator(Sel.kindleFileInput)).toBeVisible();
    await expect(authedPage.locator(Sel.readwiseCsvFileInput)).toBeVisible();
  });

  test('obsidian export: folder check, errors, and turning it off', async ({ authedPage: page, app }) => {
    const box = page.locator('#obsidian-sync-container');
    const enabled = box.locator('input[name=enabled]');
    const reopen = async () => {
      await page.goto('/settings');
      await box.locator('summary').click();
    };

    await reopen();
    await box.locator('#obsidian-export-dir').fill(app.tmpDir);
    await box.locator('#obsidian-export-dir').blur();
    await expect(box.locator('#export-dir-validation')).toContainText('Folder is writable');

    await enabled.check();
    await box.getByRole('button', { name: 'Save' }).click();
    await expect(box.locator('.status-line')).toContainText('Syncs');
    await reopen();
    await expect(enabled).toBeChecked();

    await enabled.uncheck();
    await box.getByRole('button', { name: 'Save' }).click();
    await expect(box.locator('.status-line')).toContainText('Automatic sync is off');
    await reopen();
    await expect(enabled).not.toBeChecked();

    await box.locator('#obsidian-export-dir').fill('/no/such/folder');
    await box.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Invalid export directory')).toBeVisible();
  });
});
