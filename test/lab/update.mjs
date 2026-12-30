// usage: node update.mjs LINK EXPECTED_VERSION SHOT [error text] - presses the update button and waits for the new version in the same window
import { createRequire } from 'module';const { chromium } = createRequire('/opt/node22/lib/node_modules/')('playwright');
const [,,link,want,shot,error]=process.argv;const b=await chromium.launch();const p=await (await b.newContext({viewport:{width:1360,height:820},locale:'it-IT'})).newPage();p.setDefaultTimeout(15000);
const errs=[];p.on('pageerror',e=>errs.push(e.message));
await p.goto(link);await p.waitForSelector('.gate, nav');if(await p.locator('.gate').count()){for(const i of [0,1])await p.locator('.gate label.check input').nth(i).check();await p.click('.gate button.primary');}
await p.waitForSelector('.beta-bar.update');await p.click('nav [data-id=settings]');await p.locator('.panel',{hasText:'Aggiornamenti'}).first().scrollIntoViewIfNeeded();await p.screenshot({path:`/tmp/shots/${shot}-1.png`});
const from=await p.textContent('nav .by');const seen=new Set();const watch=setInterval(async()=>{try{for(const s of await p.locator('[role=status]').allTextContents())if(s)seen.add(s.replace(/[\d.,]+ [KM]?B/g,'#'));}catch{}},40);
const t=Date.now();await p.locator('.panel button.primary',{hasText:'Aggiorna ora'}).click();
if(error){await p.waitForSelector('#toasts .err');const m=await p.textContent('#toasts .err');console.log(m.includes(error)?'ok   refused:':'FAIL',m);await p.waitForSelector('.panel button.primary:has-text("Aggiorna ora")');console.log('ok   button is back',await p.textContent('nav .by'));}
else{await p.waitForFunction(v=>document.querySelector('nav .by')?.textContent.startsWith('v'+v+'by')||document.querySelector('nav .by')?.textContent.includes('v'+v),want,{timeout:120000});await p.waitForSelector('#toasts div');console.log('ok   updated',from,'->',await p.textContent('nav .by'),((Date.now()-t)/1000).toFixed(1)+'s',await p.textContent('#toasts'));await p.click('nav [data-id=settings]');await p.screenshot({path:`/tmp/shots/${shot}-2.png`});}
clearInterval(watch);console.log([...seen]);console.log('page errors',errs);await b.close();
