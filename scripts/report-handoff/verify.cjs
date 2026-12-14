// Run with Node and playwright-core. No Unity, upipe or source report at the receiver.
const { chromium } = require('playwright-core');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { pathToFileURL } = require('node:url');
const assert = require('node:assert/strict');
const sha = b => require('node:crypto').createHash('sha256').update(b).digest('hex');
const expected = JSON.parse(fs.readFileSync('checks.json','utf8'));
const dir = fs.mkdtempSync(path.join(os.tmpdir(), '离线 交付 '));
const out = 'evidence';
fs.mkdirSync(out, {recursive:true});

async function check(browser, ref) {
  assert.match(ref.file,/^[a-z]+\.html$/);
  const page = await browser.newPage({offline:true,viewport:{width:1200,height:970}});
  try {
    const file = path.join(dir,ref.file);
    fs.copyFileSync(path.join('reports',ref.file),file,fs.constants.COPYFILE_EXCL);
    const hash = sha(fs.readFileSync(file));
    assert.equal(hash,ref.sha256);
    const target = pathToFileURL(file).href;
    const requests = [], errors = [];
    page.on('request', req=>requests.push(req.url().split('#')[0]));
    page.on('pageerror',()=>errors.push('page error'));
    page.on('console',msg=>{if(msg.type()==='error')errors.push('console error')});
    await page.goto(target);
    const info = await page.evaluate(async () => {
      const articles = [...document.querySelectorAll('article')];
      await Promise.all([...document.images].map(im=>im.decode()));
      return {
        offline:!navigator.onLine, header:document.querySelector('header').innerText,
        localLinks:[...document.links].every(a=>a.getAttribute('href').startsWith('#step-')),
        steps:articles.map(el=>{
          const img = el.querySelector('img');
          return {id:el.id, title:el.querySelector('h2').innerText, png:img?.src,
                  w:img?.naturalWidth, h:img?.naturalHeight, text:el.innerText};
        })
      };
    });
    assert(info.offline && info.localLinks);
    assert(info.header.includes('Exit '+ref.exitCode) && info.header.includes('Sequence '+ref.status));
    assert.equal(info.steps.length, ref.steps.length);
    const digests=[];
    for(const [i,row] of info.steps.entries()) {
      const step=ref.steps[i];
      assert.equal(row.id,'step-'+step.index);
      assert(row.title.includes(step.op) && row.title.includes(step.status));
      if(step.png) {
        assert(row.png.startsWith('data:image/png;base64,') && row.w>0 && row.h>0);
        const digest=sha(Buffer.from(row.png.split(',')[1],'base64'));
        assert.equal(digest,step.png);
        digests.push(digest);
      } else {
        assert(!row.png && row.text.includes('No screenshot recorded'));
      }
    }
    if(ref.failure) {
      await page.getByText('Failed step '+ref.failure,{exact:true}).click({timeout:5000});
      const step=page.locator('article:target');
      assert.equal(await step.getAttribute('id'),'step-'+ref.failure);
      const reason=await step.locator('p.warn').first().innerText();
      assert(reason && info.header.includes(reason));
      if (ref.file==='mismatch.html') {
        assert(reason.includes('#49E0A8') && reason.includes('#FF0000'));
        const rgb = await step.locator('img').evaluate(img=>{
          const ctx=document.createElement('canvas').getContext('2d');
          ctx.drawImage(img,243,356,1,1,0,0,1,1);
          return Array.from(ctx.getImageData(0,0,1,1).data).slice(0,3);
        });
        assert.deepEqual(rgb,[73,224,168]);
      }
    }
    await page.screenshot({path:path.join(out,ref.file.replace('.html','.png'))});
    assert.deepEqual(requests,[target]); assert.deepEqual(errors,[]);
    return {file:ref.file,sha256:hash,steps:info.steps.length,exit:ref.exitCode,
      failedStep:ref.failure,offline:info.offline,requests:requests.length,pngs:digests};
  } finally { await page.close(); }
}

(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true,
    args:['--disable-background-networking','--disable-sync','--no-first-run']});
  try {
    const results={os:os.platform(),version:os.release(),chrome:browser.version(),
      runner:process.env.RUNNER_ENVIRONMENT || 'local',run:process.env.GITHUB_RUN_ID,
      commit:process.env.GITHUB_SHA,reports:[]};
    assert.equal(expected.length,4);
    for(const ref of expected) {
      const r=await check(browser,ref);
      results.reports.push(r);
      console.log(r.file,r.sha256,'offline',r.offline,'requests',r.requests,'images',r.pngs.length,'exit',r.exit);
    }
    fs.writeFileSync(path.join(out,'verified.json'),JSON.stringify(results,null,2));
  } finally {await browser.close()}
})().catch(e=>{console.error(e.message.slice(0,180),e.stack.split('\n').slice(-3));process.exitCode=1});
