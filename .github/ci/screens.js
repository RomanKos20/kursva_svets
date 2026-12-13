// Знімки екрана для звіту конвеєра. Grafana і Prometheus - односторінкові застосунки,
// тому перед знімком чекаємо появи конкретного елемента, а не фіксований час.
// Помилка знімка не зупиняє конвеєр: це докази для звіту, а не перевірка розгортання.
// Використання: node screens.js '[["url","file.png","css або text=..."], ...]'
const { chromium } = require('playwright');

(async () => {
  const shots = JSON.parse(process.argv[2]);
  const browser = await chromium.launch();
  const page = await browser.newPage({
    viewport: { width: 1600, height: 900 },
    timezoneId: 'Europe/Kyiv',
    locale: 'uk-UA',
  });
  let failed = 0;
  for (const [url, file, selector] of shots) {
    try {
      // Prometheus і Grafana постійно опитують сервер, тож 'networkidle' не настає ніколи:
      // чекаємо події load і появи конкретного елемента.
      await page.goto(url, { waitUntil: 'load', timeout: 60000 });
      if (selector) await page.waitForSelector(selector, { timeout: 60000 });
      await page.waitForTimeout(3000); // дорендерити графіки
      await page.screenshot({ path: file });
      console.log(`ok   ${file}`);
    } catch (e) {
      failed++;
      console.log(`fail ${file}: ${e.message.split('\n')[0]}`);
      await page.screenshot({ path: file }).catch(() => {});
    }
  }
  await browser.close();
  if (failed) console.log(`::warning::${failed} screenshot(s) failed`);
})();
