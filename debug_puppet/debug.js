const puppeteer = require('puppeteer');

(async () => {
  const browser = await puppeteer.launch({ headless: "new", args: ['--no-sandbox'] });
  const page = await browser.newPage();
  
  page.on('console', msg => console.log('BROWSER LOG:', msg.text()));
  page.on('pageerror', error => console.log('BROWSER ERROR:', error.message));
  
  await page.goto('http://localhost:4200/auth');
  
  await page.waitForSelector('input[type="email"]');
  await page.type('input[type="email"]', 'tester@aetra.com');
  await page.type('input[type="password"]', 'test1234');
  
  await page.evaluate(() => {
    document.querySelectorAll('button').forEach(b => {
      if(b.textContent.includes('SIGN IN')) b.click();
    });
  });
  
  await page.waitForSelector('.action-btn.logout-glow', {timeout: 10000}).catch(e => console.log('Login wait timeout'));
  
  console.log('Navigating to Document Studio...');
  await page.goto('http://localhost:4200/firm/lead/9/deal/19/documents');
  
  await new Promise(r => setTimeout(r, 5000));
  
  const loadingText = await page.evaluate(() => {
    const el = document.querySelector('.loader-full p');
    return el ? el.textContent : 'No loader found';
  });
  console.log('Loader text:', loadingText);
  
  await browser.close();
})();
