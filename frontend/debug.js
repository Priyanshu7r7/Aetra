const puppeteer = require('puppeteer');

(async () => {
  const browser = await puppeteer.launch({ headless: "new" });
  const page = await browser.newPage();
  
  page.on('console', msg => console.log('BROWSER LOG:', msg.text()));
  page.on('pageerror', error => console.log('BROWSER ERROR:', error.message));
  page.on('requestfailed', request => console.log('BROWSER NETWORK ERROR:', request.url(), request.failure().errorText));

  await page.goto('http://localhost:4200/auth');
  
  await page.waitForSelector('input[type="email"]');
  await page.type('input[type="email"]', 'tester@aetra.com');
  await page.type('input[type="password"]', 'test1234');
  
  await page.evaluate(() => {
    document.querySelectorAll('button').forEach(b => {
      if(b.textContent.includes('SIGN IN')) b.click();
    });
  });
  
  await page.waitForNavigation({ waitUntil: 'networkidle0' });
  
  console.log('Navigating to Document Studio...');
  await page.goto('http://localhost:4200/firm/lead/9/deal/19/documents', { waitUntil: 'networkidle0' });
  
  await page.waitForTimeout(3000);
  
  const loadingText = await page.evaluate(() => {
    const el = document.querySelector('.loader-full p');
    return el ? el.textContent : 'No loader found';
  });
  console.log('Loader text:', loadingText);
  
  await browser.close();
})();
