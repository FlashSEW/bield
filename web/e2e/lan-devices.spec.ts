import { expect, test } from '@playwright/test';

test('an admin registers, edits and removes a LAN device', async ({ page }, testInfo) => {
	const name = 'Demo fixture ' + testInfo.project.name;
	const address = testInfo.project.name === 'phone' ? '192.168.240.21' : '192.168.240.22';
	await page.goto('/lan-devices');
	const dialog = page.getByRole('dialog');
	const add = page.getByRole('button', { name: 'Add device', exact: true });
	await add.click();
	await dialog.getByLabel('Device name').fill(name);
	const input = dialog.getByLabel(/Private IPv4 address/);
	await input.fill('127.0.0.1');
	await expect(dialog.getByRole('combobox')).toHaveValue('other');
	const submit = dialog.getByRole('button', { name: 'Add device' });
	await submit.click();
	await expect(dialog.getByRole('alert')).toContainText('private IPv4');
	await input.fill(address);
	await submit.click();
	const row = page.getByRole('listitem').filter({ hasText: name });
	await expect(row).toContainText(address);
	await page.reload();
	await row.getByRole('button', { name: 'Edit' }).click();
	await dialog.getByRole('combobox').selectOption('server');
	await dialog.getByRole('button', { name: 'Save changes' }).click();
	await expect(row).toContainText('Server');
	await row.getByRole('button', { name: 'Remove' }).click();
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await row.getByRole('button', { name: 'Remove' }).click();
	await dialog.getByRole('button', { name: 'Remove' }).click();
	await expect(dialog).toBeHidden();
	await expect(page.getByRole('button', { name: 'Add device' })).toBeEnabled();
	await expect(row).toHaveCount(0);
});

test('a viewer opening the LAN page never requests the inventory', async ({ page }) => {
	let requests = 0;
	page.on('request', (req) => {
		if (new URL(req.url()).pathname === '/api/lan-devices') requests++;
	});
	await page.route('**/api/me', async (route) => {
		const response = await route.fetch();
		await route.fulfill({ response, json: { ...(await response.json()), role: 'viewer' } });
	});
	await page.goto('/lan-devices');
	await expect(page.getByText('Only admins can open LAN Devices')).toBeVisible();
	await expect(page.getByRole('link', { name: 'LAN Devices' })).toHaveCount(0);
	expect(requests).toBe(0);
});

test('LAN Devices preserves the admin shortcut to Alerts', async ({ page }) => {
	await page.goto('/lan-devices');
	await expect(page.getByRole('heading', { name: 'LAN Devices' })).toBeVisible();
	await page.keyboard.press('g');
	await page.keyboard.press('3');
	await expect(page).toHaveURL(/\/alerts\/?$/);
});
