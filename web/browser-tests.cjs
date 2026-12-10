module.exports = function registerBrowserTests({test, expect, open, screen, key, sessionKey}) {
  test('editor defaults to Normal and remembers mode without losing edits', async ({page}) => {
    await open(page);
    await key(page, '\x16');
    await expect(page.locator('#editor-mode')).toHaveValue('normal');
    await page.locator('.cm-content').click();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText('mode: normal\n');
    await page.locator('#editor-mode').selectOption('vim');
    await expect(page.locator('.cm-content')).toContainText('mode: normal');
    await page.locator('#editor-mode').selectOption('normal');
    await expect(page.locator('.cm-content')).toContainText('mode: normal');
    await page.locator('#apply').click();
    await expect.poll(() => screen(page)).toContain('mode: normal');
    await key(page, '\x16');
    await page.locator('#editor-mode').selectOption('vim');
    await page.locator('#cancel').click();
    await page.reload();
    await expect.poll(() => screen(page)).toContain('OUTPUT-1');
    await key(page, '\x16');
    await expect(page.locator('#editor-mode')).toHaveValue('vim');
    await page.locator('#editor-mode').selectOption('normal');
    await page.locator('#cancel').click();
    await page.reload();
    await expect.poll(() => screen(page)).toContain('OUTPUT-1');
    await key(page, '\x16');
    await expect(page.locator('#editor-mode')).toHaveValue('normal');
  });

  test('runtime assets use one build version', async ({page}) => {
    const assets = [];
    page.on('request', request => {
      const url = new URL(request.url());
      if (/\.(js|css|wasm)$/.test(url.pathname)) assets.push(url);
    });
    await open(page);
    await expect.poll(() => assets.some(url => url.pathname.endsWith('/worker.js'))).toBe(true);
    await expect.poll(() => assets.some(url => url.pathname.endsWith('/worker.wasm'))).toBe(true);
    const versions = new Set(assets.map(url => url.searchParams.get('v')));
    expect(versions.size).toBe(1);
    expect([...versions][0]).toMatch(/^[a-f0-9]{20}$/);
  });

  test('editor inserts literal tabs and displays arrows in both modes', async ({page}) => {
    await open(page);
    for (const mode of ['normal', 'vim']) {
      await page.getByRole('button', {name: 'Open pane in editor', exact: true}).click();
      await page.locator('#editor-mode').selectOption('normal');
      await page.locator('.cm-content').click();
      await page.keyboard.press('Control+a');
      await page.keyboard.insertText('a:\n');
      await page.locator('#editor-mode').selectOption(mode);
      if (mode === 'vim') {
        await page.keyboard.press('Escape');
        await page.keyboard.press('Tab');
        await expect(page.locator('.cm-hardTab')).toHaveCount(0);
        await page.keyboard.type('GA');
      }
      await page.keyboard.press('Tab');
      await page.keyboard.insertText('b: value');
      await expect(page.locator('.cm-hardTab')).toHaveCount(1);
      expect(await page.locator('.cm-hardTab').evaluate(el => getComputedStyle(el, '::before').content)).toBe('"⟶"');
      await page.locator('#apply').click();
      await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey)).toContain('\tb: value');
    }
  });

  test('Tab button follows input focus and has extra spacing', async ({page}) => {
    await open(page);
    const tab = page.getByRole('button', {name: 'Insert tab', exact: true});
    await key(page, '\x10' + '0');
    await expect(tab).toBeVisible();
    await expect(tab).toHaveCSS('margin-left', '8px');
    await key(page, '\x10' + '1');
    await expect(tab).toBeHidden();
    await key(page, '\x10' + '0');
    await expect(tab).toBeVisible();
    await page.getByRole('button', {name: 'Option settings', exact: true}).click();
    await expect(tab).toBeHidden();
  });

  test('editor Tab button inserts a hard tab', async ({page}) => {
    await open(page);
    await page.getByRole('button', {name: 'Open pane in editor', exact: true}).click();
    await page.locator('#editor-mode').selectOption('normal');
    await page.locator('.cm-content').click();
    await page.keyboard.press('Control+a');
    await page.keyboard.insertText('a:\n');
    await page.locator('#editor-tab').click();
    await page.keyboard.insertText('b: value');
    await expect(page.locator('.cm-hardTab')).toHaveCount(1);
    await page.locator('#apply').click();
    await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey)).toContain('\tb: value');
  });

  test('theme toggle is first and remembers light mode', async ({page}) => {
    await open(page);
    const toggle = page.getByRole('button', {name: 'Switch to light mode'});
    await expect(page.locator('#actions button').first()).toHaveAttribute('aria-label', 'Switch to light mode');
    await toggle.click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
    await expect(page.locator('html')).toHaveCSS('background-color', 'rgb(250, 247, 249)');
    await page.reload();
    await expect(page.getByRole('button', {name: 'Switch to dark mode'})).toBeVisible();
    await page.getByRole('button', {name: 'Open pane in editor', exact: true}).click();
    await expect(page.locator('.cm-editor')).toHaveCSS('background-color', 'rgb(255, 255, 255)');
    await page.locator('#cancel').click();
    await page.getByRole('button', {name: 'Switch to dark mode'}).click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  });
};
