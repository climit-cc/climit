import {test, expect} from '../../../.cache/web/node_modules/@playwright/test/index.mjs';

const screen = page => page.evaluate(() => window.textBrowser.screen());
const action = (page, name, text = '') => page.evaluate(([name, text]) => window.textAction(name, text), [name, text]);
const key = (page, text) => page.evaluate(text => window.textInput(text), text);
const tuiPath = process.env.TEXT_TUI_PATH || '/text/';
const sessionKey = `text:${tuiPath}:session`;
async function open(page) {
  await page.goto(tuiPath);
  await expect.poll(() => page.evaluate(() => window.textBrowser?.screen() || '')).toContain('OUTPUT-1');
}
async function chooseTask(page, name) {
  await page.getByRole('button', {name: 'Application menu'}).click();
  await page.getByRole('menuitem', {name, exact: true}).click();
}
async function editSession(page, source) {
  await action(page, 'settings');
  await expect(page.locator('#editor-dialog')).toBeVisible();
  // Use the editor's public DOM input, with Vim select-all replacement.
  await page.locator('#editor-mode').selectOption('vim');
  await page.locator('.cm-content').click();
  await page.keyboard.press('Escape');
  await page.keyboard.type('ggVG');
  await page.keyboard.type('c');
  await page.keyboard.insertText(source);
  await page.locator('#apply').click();
  await expect(page.locator('#editor-dialog')).not.toBeVisible();
}

(await import(process.env.CLI_TUI_WEB + '/browser-tests.cjs')).default({test, expect, open, screen, key, sessionKey});

test('browser shortcut routing', async ({page}) => {
  await open(page);
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.evaluate(() => navigator.clipboard.writeText('pasted_text'));
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+v');
  await expect(page.locator('#editor-dialog')).not.toBeVisible();
  await expect.poll(() => screen(page)).toContain('pasted_text');
  await editSession(page, 'layout: columns\nlive: true\ninput: keep me\noutputs:\n  1:\n    format: plain\n  2:\n    format: upper\n');
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+l');
  await expect.poll(() => screen(page)).toContain('INPUT Focused. Press Ctrl-L again to Clear.');
  await expect.poll(() => screen(page)).toContain('keep me');
  await page.keyboard.press('Control+l');
  await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey)).toContain('layout: columns');
  await expect.poll(() => screen(page)).not.toContain('keep me');
  await page.keyboard.type('focused: input');
  await expect.poll(() => screen(page)).toContain('focused: input');
  await page.getByRole('button', {name: 'Next layout', exact: true}).click();
  await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey)).not.toContain('layout: columns');
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+c');
  await page.keyboard.press('Control+c');
  await expect(page.locator('#resume')).not.toBeVisible();
  await page.getByRole('button', {name: 'Open pane in editor', exact: true}).click();
  await expect(page.locator('#editor-dialog')).toBeVisible();
  await page.locator('#cancel').click();
  await expect(page.getByRole('button', {name: 'Give output to input'})).toHaveCount(0);
  await page.getByRole('button', {name: 'Help', exact: true}).click();
  await expect(page.getByRole('dialog', {name: 'Text CLI Guide'})).toBeVisible();
  await expect(page.locator('#help-dialog')).toContainText('counting options');
  await page.keyboard.press('Escape');
  await expect(page.locator('#help-dialog')).not.toBeVisible();
  await expect(page.locator('.xterm-helper-textarea')).toBeFocused();
  await page.keyboard.press('Control+h');
  await expect.poll(() => screen(page)).toContain('Browser-reserved');
  await key(page, '\x1b');
  await expect.poll(() => screen(page)).not.toContain('Browser-reserved');
  await expect(page.getByRole('button', {name: 'Save and quit', exact: true})).toHaveCount(0);
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+q');
  await page.getByRole('button', {name: 'Open pane in editor', exact: true}).click();
  await expect(page.locator('#editor-dialog')).toBeVisible();
  await page.locator('#cancel').click();
});

test('storage failures do not prevent processing and clipboard fallback works', async ({page}) => {
  await page.addInitScript(() => {
    Storage.prototype.setItem = () => {throw new Error('storage denied');};
    Object.defineProperty(navigator, 'clipboard', {value: {readText: () => Promise.reject(new Error('denied')), writeText: () => Promise.reject(new Error('denied'))}});
  });
  await open(page);
  await key(page, '\x0c'); await action(page, 'paste', 'a: still works\n');
  await expect.poll(() => screen(page)).toContain('still works');
  await expect(page.locator('#status')).toContainText('could not be saved');
  await action(page, 'copy');
  await expect(page.locator('#editor-dialog')).toBeVisible();
  await expect(page.locator('#apply')).toBeHidden();
  await page.locator('#cancel').click();

});

test('Vim save and discard commands and CLI command preview', async ({page}) => {
  await open(page);
  await key(page, '\x16');
  await page.locator('#editor-mode').selectOption('vim');
  await page.locator('.cm-content').click();
  await page.keyboard.press('Escape'); await page.keyboard.type('ggVGc');
  await page.keyboard.insertText('vim: saved\n');
  await page.keyboard.press('Escape'); await page.keyboard.type(':wq'); await page.keyboard.press('Enter');
  await expect(page.locator('#editor-dialog')).not.toBeVisible();
  await expect.poll(() => screen(page)).toContain('vim: saved');
  await key(page, '\x16'); await page.locator('.cm-content').click();
  await page.keyboard.press('Escape'); await page.keyboard.type('ggVGc'); await page.keyboard.insertText('discarded: true\n');
  await page.keyboard.press('Escape'); await page.keyboard.type(':q'); await page.keyboard.press('Enter');
  await expect(page.locator('#editor-error')).toContainText('Unsaved changes');
  await page.keyboard.type(':q!'); await page.keyboard.press('Enter');
  await expect(page.locator('#editor-dialog')).not.toBeVisible();
  await page.getByRole('button', {name: 'Application menu'}).click();
  await page.getByRole('menuitem', {name: 'Show CLI cmd'}).click();
  await expect.poll(() => screen(page)).toContain('text');
});

test('Vim opens and returns to the current input line', async ({page}) => {
  await open(page);
  await key(page, '\x1b[H\x1b[B\x16');
  await expect(page.locator('#editor-dialog')).toBeVisible();
  await page.locator('#editor-mode').selectOption('vim');
  await page.keyboard.type('i');
  await page.keyboard.insertText('edited: ');
  await page.keyboard.press('Escape');
  await page.keyboard.type(':wq');
  await page.keyboard.press('Enter');
  await expect(page.locator('#editor-dialog')).not.toBeVisible();
  await expect.poll(() => screen(page)).toContain('edited: And carried');
  await key(page, '!');
  await expect.poll(() => screen(page)).toContain('!edited: And carried');
});

test('six-pane focus and mouse buttons use the shared TUI', async ({page}) => {
  await open(page);
  const outputs = Array.from({length: 6}, (_, i) => `  ${i + 1}:\n    format: ${i % 2 ? 'upper' : 'plain'}\n`).join('');
  await editSession(page, `layout: grid\nlive: true\ninput: "key: value\\n"\noutputs:\n${outputs}`);
  await expect.poll(() => screen(page)).toContain('OUTPUT-6');
  await expect.poll(async () => ((await screen(page)).match(/key: value/g) || []).length).toBe(4);
  await expect.poll(async () => ((await screen(page)).match(/KEY: VALUE/g) || []).length).toBe(3);
  for (let i = 1; i <= 6; i++) {
    await key(page, `\x10${i}\x16`);
    await expect(page.locator('#editor-dialog')).toBeVisible();
    await expect(page.locator('#apply')).toBeHidden();
    await expect(page.locator('.cm-content')).toContainText(i % 2 ? 'key: value' : 'KEY: VALUE');
    await page.locator('#cancel').click();
  }
  await key(page, '\x100\x16');
  await expect(page.locator('#apply')).toBeVisible();
  await page.locator('#cancel').click();
  await page.getByRole('button', {name: 'Application menu'}).click();
  await expect(page.getByRole('menuitem').nth(0)).toHaveText('Share URL');
  await expect(page.getByRole('menuitem').nth(3)).toHaveText('Shortcuts (Ctrl-H)');
  await expect(page.getByRole('menuitem', {name: 'Browser view'})).toHaveCount(0);
  await page.getByRole('menuitem', {name: 'Shortcuts'}).click();
  await expect.poll(() => screen(page)).toContain('SHORTCUTS');
  await expect.poll(() => screen(page)).toContain('Shortcut keys:');
});

test('browser TUI shows hover feedback on clickable labels', async ({page}) => {
  await open(page);
  const terminalScreen = page.locator('.xterm-screen');
  const labels = terminalScreen.locator('.xterm-rows');
  for (const name of ['[↑]', '[X]', '[Uppercase ▾]']) {
    const label = labels.getByText(name, {exact: true});
    await label.hover();
    await expect(terminalScreen).toHaveCSS('cursor', 'pointer');
    await expect(label).toHaveCSS('text-decoration-line', 'underline');
  }
  const body = labels.getByText('THERE ONCE WAS A SNAIL WHO WROTE CODE', {exact: true});
  await body.hover();
  await expect(terminalScreen).not.toHaveCSS('cursor', 'pointer');
  await labels.getByText('[↑]', {exact: true}).hover();
  await expect(terminalScreen).toHaveCSS('cursor', 'pointer');
  await page.getByRole('navigation').getByRole('link', {name: 'CLImiT'}).hover();
  await expect(terminalScreen).not.toHaveCSS('cursor', 'pointer');
});

test('pane header borders align with their top corners', async ({page}) => {
  await open(page);
  const lines = (await screen(page)).split('\n');
  const heading = lines.findIndex(line => line.includes('OUTPUT-1'));
  const columns = (line, pattern) => Array.from(line.matchAll(pattern), match => match.index);
  expect(columns(lines[heading], /│/g)).toEqual(columns(lines[heading - 1], /[╭╮]/g));
});

test('main TUI hover tips wait and appear in the top bar', async ({page}) => {
  await open(page);
  const labels = page.locator('.xterm-rows');
  const top = async () => (await screen(page)).split('\n')[0];
  await labels.getByText('[X]', {exact: true}).hover();
  await page.waitForTimeout(500);
  expect(await top()).not.toContain('Clear input');
  await expect.poll(top).toContain('Clear input');
  const outputHeading = labels.locator(':scope > div').filter({hasText: '[Uppercase ▾]'});
  await outputHeading.getByText('[≡]', {exact: true}).first().hover();
  await expect.poll(top).not.toContain('Clear input');
  await expect.poll(top).toContain('Open options for this output pane (Ctrl-O)');
  await labels.getByText('[Uppercase ▾]', {exact: true}).hover();
  await expect.poll(top).toContain('Select an output format');
  await page.getByRole('button', {name: 'Application menu', exact: true}).hover();
  await expect.poll(top).toContain('Task menu (Ctrl-Space)');
  await labels.getByText('[>]', {exact: true}).hover();
  await expect.poll(top).toContain('Redo. Hold to repeat (inactive)');
  await expect(page.locator('.xterm-screen')).not.toHaveCSS('cursor', 'pointer');
});

test('input controls clear, undo, and redo', async ({page}) => {
  await open(page);
  const labels = page.locator('.xterm-rows');
  const title = async () => (await screen(page)).split('\n').find(row => row.includes('INPUT'));
  await expect.poll(title).toMatch(/INPUT +\[⟶\] \[<\] \[>\] \[X\] │/);
  await labels.getByText('[X]', {exact: true}).click();
  await expect.poll(() => screen(page)).not.toContain('There once was a snail');
  await labels.getByText('[<]', {exact: true}).click();
  await expect.poll(() => screen(page)).toContain('There once was a snail');
  await labels.getByText('[>]', {exact: true}).click();
  await expect.poll(() => screen(page)).not.toContain('There once was a snail');

  const inputLine = async (line) => {
    const rows = (await screen(page)).split('\n');
    const header = rows.findIndex(row => row.includes('INPUT'));
    return rows[header + line]?.split('│')[1]?.trim();
  };
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.type('typing');
  await page.keyboard.press('Enter');
  await page.keyboard.type('burst');
  await expect.poll(() => inputLine(2)).toBe('2 burst');
  await labels.getByText('[<]', {exact: true}).click();
  await expect.poll(() => inputLine(1)).toBe('1');
  await labels.getByText('[>]', {exact: true}).click();
  await expect.poll(() => inputLine(1)).toBe('1 typing');
  await expect.poll(() => inputLine(2)).toBe('2 burst');
});

test('holding input history buttons repeats until release', async ({page}) => {
  await open(page);
  const labels = page.locator('.xterm-rows');
  const inputText = async () => (await screen(page)).split('\n').map(row => row.split('│')[1]).join('\n');
  for (let i = 1; i <= 5; i++) {
    await action(page, 'paste', `\nhistory step ${i}`);
    await expect.poll(inputText).toContain(`history step ${i}`);
  }

  await labels.getByText('[<]', {exact: true}).hover();
  await page.mouse.down();
  await expect.poll(inputText, {intervals: [20]}).not.toContain('history step 4');
  await page.mouse.up();
  await page.waitForTimeout(400);
  expect(await inputText()).toContain('history step 3');

  await labels.getByText('[>]', {exact: true}).hover();
  await page.mouse.down();
  await expect.poll(inputText).toContain('history step 5');
  await page.mouse.up();
});

test('input icon preference stays local and survives reload', async ({page}) => {
  await open(page);
  const labels = page.locator('.xterm-rows');
  await page.getByRole('button', {name: 'Application menu'}).click();
  await page.getByRole('menuitem', {name: 'Options'}).click();
  await labels.getByText('[Input icons: Auto ▾]', {exact: true}).click();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect.poll(() => screen(page)).toContain('[Input icons: Unicode ▾]');
  await expect.poll(() => page.evaluate(() => localStorage.getItem('climit:input-icons')))
    .toBe('unicode');
  await editSession(page, 'layout: columns\ninput: local glyphs\noutputs:\n  1:\n    format: plain\n');
  const savedSession = () => page.evaluate(key => localStorage.getItem(key) ?? '', sessionKey);
  await expect.poll(savedSession).toContain('local glyphs');
  expect(await savedSession()).not.toContain('input-icons');

  await page.reload();
  await expect.poll(() => screen(page)).toMatch(/INPUT +\[⟶\] \[↶\] \[↷\] \[×\]/);
});

test('portrait panes and full-screen options close button', async ({page}) => {
  await page.setViewportSize({width: 390, height: 844});
  await open(page);
  await expect.poll(() => screen(page)).toContain('INPUT');
  await expect.poll(() => screen(page)).not.toContain('OUTPUT-2');
  await chooseTask(page, 'Options');
  await expect.poll(() => screen(page)).toMatch(/OPTIONS(?: OUTPUT-\d)? +\[Close\]/);
  await expect.poll(() => screen(page)).not.toContain('OUTPUT-1');
  await page.locator('.xterm-rows').getByText('[Close]', {exact: true}).click();
  await expect.poll(() => screen(page)).toContain('INPUT');
  await expect.poll(() => screen(page)).toContain('OUTPUT-1');
  await expect.poll(() => screen(page)).not.toContain('[Close]');
  const outputTitle = await page.evaluate(() => {
    const lines = window.textBrowser.screen().split('\n');
    const row = lines.findIndex(line => line.includes('[OUTPUT-1'));
    const rect = document.querySelector('.xterm-screen').getBoundingClientRect();
    const measure = document.querySelector('.xterm-char-measure-element');
    const cell = measure.getBoundingClientRect();
    return {x: rect.left + 4 * cell.width / measure.textContent.length, y: rect.top + (row + .5) * cell.height};
  });
  await page.mouse.click(outputTitle.x, outputTitle.y);
  await expect.poll(() => screen(page)).toContain('Select:');
  await key(page, '\x1b[B\r');
  await expect.poll(() => screen(page)).toContain('[OUTPUT-2');
  await expect.poll(() => screen(page)).not.toContain('[OUTPUT-1');
  await page.setViewportSize({width: 844, height: 390});
  await expect.poll(async () => (await screen(page)).split('\n').some(line => line.includes('INPUT') && line.includes('[OUTPUT-2'))).toBe(true);
  await chooseTask(page, 'Options');
  await expect.poll(() => screen(page)).toMatch(/OPTIONS(?: OUTPUT-\d)? +\[Close\]/);
  await expect.poll(() => screen(page)).not.toContain('[OUTPUT-2');
  await key(page, '\x1b');
  await expect.poll(() => screen(page)).toContain('[OUTPUT-2');


  await page.setViewportSize({width: 1400, height: 900});
  await expect.poll(() => screen(page)).toContain('OUTPUT-2');
});

test('the CLImiT toolbar link opens the homepage in a new tab', async ({page}) => {
  await page.context().route('https://climit.cc/', route =>
    route.fulfill({body: '<title>CLImiT</title>', contentType: 'text/html'}));
  await open(page);
  const tuiURL = page.url();
  const link = page.getByRole('navigation').getByRole('link', {name: 'CLImiT'});
  const opened = page.waitForEvent('popup');
  await link.click();
  const popup = await opened;
  await expect(popup).toHaveURL('https://climit.cc/');
  await expect(page).toHaveURL(tuiURL);
  await popup.close();
});

test('the application menu opens About and the project link opens in a new tab', async ({page}) => {
  await page.context().route('https://github.com/**', route => route.fulfill({body: '<title>Repository</title>', contentType: 'text/html'}));
  await open(page);
  const trigger = page.getByRole('button', {name: 'Application menu'});
  await trigger.click();
  await page.getByRole('menuitem', {name: 'About'}).click();
  const dialog = page.getByRole('dialog', {name: 'About', exact: true});
  await expect(dialog).toContainText('Edit text and compare transformations side by side.');
  await expect(dialog.getByRole('link', {name: 'https://climit.cc/', exact: true}))
    .toHaveAttribute('href', 'https://climit.cc/');
  const destination = 'https://github.com/climit-cc/climit';
  const link = dialog.getByRole('link', {name: destination, exact: true});
  await expect(dialog.getByRole('link')).toHaveCount(2);
  await expect(link).toHaveAttribute('href', destination);
  const opened = page.waitForEvent('popup');
  await link.click();
  const popup = await opened;
  await popup.waitForLoadState();
  expect(popup.url()).toBe(destination);
  await popup.close();
  await page.bringToFront();
  await dialog.getByRole('button', {name: 'Close'}).click();
  await expect(dialog).toBeHidden();
  await expect.poll(() => screen(page)).toContain('OUTPUT-1');
});

test('mobile viewport keeps toolbar and terminal header visible', async ({browser}) => {
  const context = await browser.newContext({viewport: {width: 390, height: 844}, isMobile: true, hasTouch: true});
  const page = await context.newPage();
  try {
    await page.goto(new URL(tuiPath, 'http://127.0.0.1:8017').href);
    await expect.poll(() => screen(page)).toContain('OUTPUT-1');
    const inputTarget = await page.locator('.xterm-screen').boundingBox();
    await page.touchscreen.tap(inputTarget.x + 80, inputTarget.y + 60);
    await expect(page.locator('.xterm-helper-textarea')).toHaveJSProperty('readOnly', false);
    await page.evaluate(() => window.scrollTo(0, 100));
    await expect.poll(() => page.locator('header').evaluate(el => el.getBoundingClientRect().top >= window.visualViewport.offsetTop)).toBe(true);
    await expect(page.getByRole('button', {name: 'Help', exact: true})).toBeInViewport();
    await expect(page.getByRole('button', {name: 'Application menu'})).toBeInViewport();
    await expect(page.getByRole('navigation').getByRole('link', {name: 'CLImiT'})).toBeInViewport();
    await page.setViewportSize({width: 390, height: 420});
    await page.locator('.xterm-helper-textarea').evaluate(el => {
      el.style.top = '2000px';
      el.style.left = '2000px';
    });
    await expect.poll(() => page.locator('.xterm-helper-textarea').evaluate(el => {
      const rect = el.getBoundingClientRect();
      return rect.top >= 0 && rect.bottom <= window.visualViewport.height;
    })).toBe(true);
    await page.keyboard.insertText('x');
    await expect.poll(() => screen(page)).toContain('x');

    await expect(page.getByRole('button', {name: 'Help', exact: true})).toBeInViewport();
    await expect.poll(() => screen(page)).toContain('OUTPUT-1');
  } finally {await context.close();}
});


test('clipboard and layout notices fade beside Share', async ({page}) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await open(page);
  await action(page, 'copy');
  await expect.poll(() => screen(page)).toContain('[↑]  Copied');
  await page.getByRole('button', {name: 'Application menu'}).click();
  await page.getByRole('menuitem', {name: 'Share URL'}).click();
  await expect.poll(() => screen(page)).toContain('[↑]  Share URL copied');
  await page.getByRole('button', {name: 'Next layout', exact: true}).click();
  const notice = /\[↑\]  (Columns|Stacked|Rows|Grid)/;
  await expect.poll(() => screen(page)).toMatch(notice);
  await expect.poll(() => screen(page)).not.toMatch(notice);
});

test('vertical touch swipes scroll the starting output pane', async ({page}) => {
  await page.setViewportSize({width: 390, height: 844});
  await open(page);
  const content = Array.from({length: 80}, (_, i) => `- row${String(i).padStart(3, '0')}`).join('\n') + '\n';
  await editSession(page, `layout: columns\nlive: true\ninput: ${JSON.stringify(content)}\noutputs:\n  1:\n    format: plain\n`);
  await expect.poll(() => screen(page)).toContain('[OUTPUT-1');
  await expect.poll(async () => (await screen(page)).split('[OUTPUT-1')[1]).toContain('row000');
  const before = await screen(page);
  await page.evaluate(() => {
    const el = document.querySelector('.xterm-screen');
    const rect = el.getBoundingClientRect();
    const lines = window.textBrowser.screen().split('\n');
    const outputRow = lines.findIndex(line => line.includes('[OUTPUT-1'));
    const x = rect.left + 100;
    const y = rect.top + (outputRow + 4) * rect.height / lines.length;
    const send = (type, cy, ending = false) => {
      const touch = new Touch({identifier: 1, target: el, clientX: x, clientY: cy});
      el.dispatchEvent(new TouchEvent(type, {bubbles: true, cancelable: true, touches: ending ? [] : [touch], changedTouches: [touch]}));
    };
    send('touchstart', y);
    send('touchmove', y - 180);
    send('touchend', y - 180, true);
  });
  await expect.poll(async () => (await screen(page)).split('[OUTPUT-1')[1]).not.toContain('row000');
  const after = await screen(page);
  expect(after.split('[OUTPUT-1')[0]).toBe(before.split('[OUTPUT-1')[0]);
  expect(after.split('[OUTPUT-1')[1]).not.toContain('row000');
});

test('desktop options overlay dismisses on outside click', async ({page}) => {
  await open(page);
  const before = await screen(page);
  await chooseTask(page, 'Options');
  await expect.poll(() => screen(page)).toContain('[Close]');
  const box = await page.locator('.xterm-screen').boundingBox();
  await page.mouse.click(box.x + 2, box.y + 60);
  await expect.poll(() => screen(page)).not.toContain('[Close]');
  await expect.poll(() => screen(page)).toContain('INPUT');
  expect((await screen(page)).split('\n')[2]).toBe(before.split('\n')[2]);
  await page.getByRole('button', {name: 'Help', exact: true}).click();
  await expect(page.locator('#help-dialog')).toBeVisible();
  await page.mouse.click(1, 1);
  await expect(page.locator('#help-dialog')).not.toBeVisible();
});

test('phone navigation keeps terminal keyboard disabled', async ({browser}) => {
  const context = await browser.newContext({
    viewport: {width: 390, height: 844}, isMobile: true, hasTouch: true,
    baseURL: 'http://127.0.0.1:8017',
  });
  const page = await context.newPage();
  try {
    await open(page);
    const textarea = page.locator('.xterm-helper-textarea');
    await expect(textarea).toHaveJSProperty('readOnly', true);
    let box = await page.locator('.xterm-screen').boundingBox();
    await page.touchscreen.tap(box.x + 80, box.y + 60);
    await expect(textarea).toHaveJSProperty('readOnly', false);
    await page.keyboard.insertText('phone-input');
    await expect.poll(() => screen(page)).toContain('phone-input');
    await page.getByRole('button', {name: 'Application menu'}).tap();
    await page.getByRole('menuitem', {name: 'Options', exact: true}).tap();
    await expect.poll(() => screen(page)).toContain('[Close]');
    await expect(textarea).toHaveJSProperty('readOnly', true);
    await key(page, '\x1b');
    box = await page.locator('.xterm-screen').boundingBox();
    await page.touchscreen.tap(box.x + 80, box.y + box.height * .75);
    await expect(textarea).toHaveJSProperty('readOnly', true);
  } finally {await context.close();}
});

test('phone maximize expands and restores the focused pane', async ({page}) => {
  await open(page);
  for (const size of [{width: 390, height: 844}, {width: 844, height: 390}]) {
    await page.setViewportSize(size);
    await key(page, '\x10' + '0');
    await key(page, '\x18');
    await expect.poll(() => screen(page)).toContain('INPUT');
    await expect.poll(() => screen(page)).not.toContain('[OUTPUT-1');
    await key(page, '\x18');
    await expect.poll(() => screen(page)).toContain('[OUTPUT-1');
    await key(page, '\x10' + '1');
    await key(page, '\x18');
    await expect.poll(() => screen(page)).toContain('[OUTPUT-1');
    await expect.poll(() => screen(page)).not.toContain('INPUT');
    await key(page, '\x18');
    await expect.poll(() => screen(page)).toContain('INPUT');
  }
});

test('command preview closes by tapping Close', async ({page}) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  for (const size of [{width: 1400, height: 900}, {width: 390, height: 844}]) {
    await page.setViewportSize(size);
    await open(page);
    await key(page, '\x0c');
    await action(page, 'paste', 'a: b');
    await chooseTask(page, 'Show CLI cmd');
    await expect.poll(() => screen(page)).toContain('[Close]');
    expect(await screen(page)).not.toContain('Press any key');
    // xterm paints DOM spans asynchronously. Use its cell grid for the
    // mouse position, so a stale span cannot provide last frame's bounds.
    const button = await page.evaluate(() => {
      const lines = window.textBrowser.screen().split('\n');
      const row = lines.findIndex(line => line.includes('[Close]'));
      const column = lines[row].indexOf('[Close]');
      const {width, height} = window.textBrowser.size();
      const rect = document.querySelector('.xterm-screen').getBoundingClientRect();
      return {
        x: rect.x + (column + 3.5) * rect.width / width,
        y: rect.y + (row + 0.5) * rect.height / height,
      };
    });
    await page.mouse.click(button.x, button.y);

    await expect.poll(() => screen(page)).not.toContain('[Close]');
    await expect.poll(() => screen(page)).toContain('INPUT');
    await chooseTask(page, 'Show CLI cmd');
    await expect.poll(() => screen(page)).toContain('[Close]');
    const bounds = await page.locator('.xterm-screen').boundingBox();
    await page.mouse.click(bounds.x + 1, bounds.y + 1);
    await expect.poll(() => screen(page)).not.toContain('[Close]');
    await expect.poll(() => screen(page)).toContain('INPUT');
  }
});

test('Copy Settings imports and downloads both sections on a phone', async ({browser}) => {
  const context = await browser.newContext({
    viewport: {width: 390, height: 844}, isMobile: true, hasTouch: true,
    baseURL: 'http://127.0.0.1:8017',
  });
  const page = await context.newPage();
  const tap = async (label, rowIncludes = label, section) => {
    await expect.poll(() => screen(page)).toContain(section ?? rowIncludes);
    const {x, y} = await page.evaluate(({label, rowIncludes, section}) => {
      const lines = window.textBrowser.screen().split('\n');
      const heading = section ? lines.findIndex(line => line.includes(section)) : -1;
      const row = lines.findIndex((line, i) => i > heading && line.includes(rowIncludes));
      const col = lines[row].indexOf(label);
      if (col < 0) throw new Error(lines[row]);
      const rect = document.querySelector('.xterm-screen').getBoundingClientRect();
      const {width, height} = window.textBrowser.size();
      return {x: rect.x + (col + 1.5) * rect.width / width,
        y: rect.y + (row + .5) * rect.height / height};
    }, {label, rowIncludes, section});
    await page.touchscreen.tap(x, y);
  };
  const openTransfer = async () => {
    await tap('[Copy Settings]');
    await expect.poll(() => screen(page)).toContain('Copy Settings for OUTPUT-1');
    expect(await screen(page)).toContain('[↑]');
    await expect(page.locator('#menu-trigger')).toBeHidden();
    await expect(page.locator('.xterm-helper-textarea')).toHaveJSProperty('readOnly', true);
  };
  try {
    await open(page);
    await tap('[≡]', '[OUTPUT-1');
    await key(page, '\x1b[A\x1b[A');
    await openTransfer();
    await tap('[Copy]', '[Copy]', 'Copy to:');
    expect(await screen(page)).toContain('Copy Settings for OUTPUT-1');
    expect(await screen(page)).not.toContain('select a destination');
    await tap('[Cancel]');
    await expect.poll(() => screen(page)).not.toContain('Copy Settings for OUTPUT-1');
    expect(await screen(page)).not.toContain('Cancelled');
    await openTransfer();
    await tap('[ ] Options', '[ ] Options', 'Read from file:');
    await tap('[ ] Plugins', '[ ] Plugins', 'Read from file:');
    await tap('[Read]', '[Read]', 'Read from file:');
    await expect(page.locator('#file-dialog')).toBeVisible();
    await page.locator('#file-input').setInputFiles({
      name: 'settings.yaml', mimeType: 'application/yaml',
      buffer: Buffer.from('prefix: six\nplugins: {decorate: false}\n'),
    });
    await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey))
      .toMatch(/prefix: six[\s\S]*decorate: false/);
    await expect.poll(() => screen(page)).toContain('Settings loaded');
    await openTransfer();
    await tap('[ ] OUTPUT-2', '[ ] OUTPUT-2', 'Copy to:');
    await tap('[ ] Options', '[ ] Options', 'Copy to:');
    await tap('[Copy]', '[Copy]', 'Copy to:');
    await expect.poll(() => screen(page)).toContain('[↑]  Copied');
    await expect.poll(() => page.evaluate(key => localStorage.getItem(key), sessionKey))
      .toMatch(/\n  2:\n(?:    [^\n]*\n)*    prefix: six\n/);
    await openTransfer();
    await tap('[ ] Options', '[ ] Options', 'Write to file:');
    await tap('[ ] Plugins', '[ ] Plugins', 'Write to file:');
    await tap('[Write]', '[Write]', 'Write to file:');
    const exported = page.waitForEvent('download');
    await page.locator('#file-new').click();
    const download = await exported;
    await expect.poll(() => screen(page)).toContain('Settings exported');
    const {readFile} = await import('node:fs/promises');
    const yaml = await readFile(await download.path(), 'utf8');
    expect(yaml).toContain('prefix: six');
    expect(yaml).toContain('decorate: false');
  } finally {
    await context.close();
  }
});

test('file menu imports and downloads when native pickers are unavailable', async ({page}) => {
  await page.addInitScript(() => {
    window.showOpenFilePicker = undefined;
    window.showSaveFilePicker = undefined;
  });
  await open(page);
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Control+Space');
  const openItem = page.getByRole('menuitem', {name: 'Open (Ctrl-O)', exact: true});
  await expect(openItem).toBeVisible();
  await expect(page.getByRole('menuitem', {name: 'Download (Ctrl-S)'})).toBeVisible();
  await openItem.hover();
  const top = async () => (await screen(page)).split('\n')[0];
  await expect.poll(top).toContain('Open (Ctrl-O)');
  expect(await top()).not.toContain('(inactive)');
  await expect(page.getByRole('menuitem', {name: 'Save', exact: true})).toHaveCount(0);
  await page.keyboard.press('Escape');
  await key(page, '\x100');
  await page.locator('.xterm-helper-textarea').focus();
  const chosen = page.waitForEvent('filechooser');
  await page.keyboard.press('Control+o');
  const chooser = await chosen;
  await chooser.setFiles({name: 'local.txt', mimeType: 'text/plain', buffer: Buffer.from('file sample\n')});
  await expect.poll(() => screen(page)).toContain('FILE SAMPLE');
  await page.locator('.xterm-rows').getByText('FILE SAMPLE', {exact: true}).click();
  const downloaded = page.waitForEvent('download');
  await page.keyboard.press('Control+s');
  const file = await downloaded;
  expect(file.suggestedFilename()).toBe('output-1.txt');
  const {readFile} = await import('node:fs/promises');
  expect(await readFile(await file.path(), 'utf8')).toContain('FILE SAMPLE');
  await page.getByRole('button', {name: 'Application menu'}).click();
  await page.getByRole('menuitem', {name: 'Show CLI cmd'}).click();
  await expect.poll(() => screen(page)).toMatch(/\.\/text .*local\.txt/);
});

test('native file menu saves input and exports an output separately', async ({page}) => {
  await page.addInitScript(() => {
    window.fileWrites = {};
    window.FileSystemFileHandle = class {
      constructor(name) { this.name = name; }
      getFile() { return new File(['original input\n'], this.name); }
      requestPermission() { return Promise.resolve('granted'); }
      createWritable() {
        return {
          write: text => { window.fileWrites[this.name] = text; },
          close: () => {},
        };
      }
    };
    window.showOpenFilePicker = async () => [new FileSystemFileHandle('opened.txt')];
    window.showSaveFilePicker = async () => new FileSystemFileHandle('export.txt');
  });
  await open(page);
  const trigger = page.getByRole('button', {name: 'Application menu'});
  await trigger.click();
  await expect(page.getByRole('menuitem', {name: 'Save', exact: true})).toBeDisabled();
  await page.getByRole('menuitem', {name: 'Open (Ctrl-O)', exact: true}).click();
  await expect.poll(() => screen(page)).toContain('ORIGINAL INPUT');
  await trigger.click();
  await expect(page.getByRole('menuitem', {name: 'Save (Ctrl-S)', exact: true})).toBeEnabled();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+s');
  await expect.poll(() => page.evaluate(() => window.fileWrites['opened.txt'])).toBe('original input\n');
  await page.locator('.xterm-rows').getByText('ORIGINAL INPUT', {exact: true}).click();
  await trigger.click();
  await expect(page.getByRole('menuitem', {name: 'Save to (Ctrl-S)', exact: true})).toBeEnabled();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+s');
  await expect.poll(() => page.evaluate(() => window.fileWrites['export.txt'])).toContain('ORIGINAL INPUT');
});
