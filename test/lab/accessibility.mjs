// Checks contrast, labels, keyboard and 200% zoom. usage: node accessibility.mjs LINK AXE_JS
// AXE_JS is axe-core's axe.min.js (npm). The program must have been started by run.sh.
import { createRequire } from 'module';const { chromium } = createRequire('/opt/node22/lib/node_modules/')('playwright');
const [,,link,axe]=process.argv;const b=await chromium.launch();let bad=0;
const c=await b.newContext({viewport:{width:1360,height:820},locale:'it-IT',bypassCSP:true});const p=await c.newPage();p.setDefaultTimeout(9000);
const check=async(name)=>{await p.waitForTimeout(400);if(!await p.evaluate(()=>!!window.axe))await p.addScriptTag({path:axe});
 const r=await p.evaluate(()=>axe.run(document,{runOnly:['wcag2a','wcag2aa','wcag21a','wcag21aa']}));
 console.log(r.violations.length?'FAIL':'ok  ',name);for(const v of r.violations){bad++;console.log('   ',v.id,v.impact);for(const n of v.nodes.slice(0,3))console.log('       ',n.target.join(' '),(n.any[0]?.message||n.failureSummary).slice(0,160));}
 const wide=await p.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1);if(wide){bad++;console.log('    page wider than the window');}};
await p.goto(link);await p.waitForSelector('.gate');await check('licence');
for(const i of [0,1])await p.locator('.gate label.check input').nth(i).check();await p.click('.gate button.primary');await p.waitForSelector('nav');
await p.fill('.range','10.77.0.1-80');await p.click('.bar .primary');await p.waitForSelector('.bar .stop');await p.waitForSelector('.bar .primary',{timeout:40000});await p.click('tr[data-ip="10.77.0.10"] td.nm');
const pages=async(theme)=>{for(const id of await p.locator('nav [data-id]').evaluateAll(l=>l.map(x=>x.dataset.id))){await p.click(`nav [data-id=${id}]`);await check(theme+' '+id);}};
await pages('light');
await p.evaluate(()=>{document.documentElement.dataset.theme='dark';});await pages('dark');
await p.evaluate(()=>{document.documentElement.dataset.theme='light';});
await p.setViewportSize({width:680,height:410});await pages('200%'); // what is left of the window at double size
await p.setViewportSize({width:1360,height:820});
await p.click('nav [data-id=scan]');const seen=new Set();for(let i=0;i<60;i++){await p.keyboard.press('Tab');const s=await p.evaluate(()=>{const e=document.activeElement;if(e===document.body)return'';const o=getComputedStyle(e);return e.tagName+'|'+(o.outlineStyle!=='none'||o.boxShadow!=='none')+'|'+(e.textContent||e.placeholder||e.ariaLabel||'').slice(0,20);});if(s)seen.add(s);}
const blind=[...seen].filter(s=>s.includes('|false|'));if(blind.length){bad++;console.log('FAIL no visible focus',blind);}else console.log('ok   keyboard',seen.size,'stops with visible focus');
await b.close();console.log(bad?bad+' problems':'all ok');process.exit(bad?1:0);
