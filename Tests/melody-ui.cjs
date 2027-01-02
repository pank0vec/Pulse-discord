const assert=require('node:assert/strict')
const path=require('node:path')
const {pathToFileURL}=require('node:url')
const {chromium}=require('playwright')
;(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']})
 try{
 const page=await browser.newPage({viewport:{width:1070,height:810}})
 const errors=[];page.on('pageerror',e=>errors.push(String(e)))
 await page.addInitScript(()=>{
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:false,VisualStyle:'dots',NoWarnings:true,MelodyBeta:false,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[],ActiveCard:''}
  window.online=false;window.learned=2;window.matched=false
  window.snapshot=async()=>{
   const pending=opts.MelodyBeta&&!window.matched
   const title=window.matched?'Matched by audio':'Original video title'
   return {track:pending?{}:{title,artist:'Sample Artist',player:'www.youtube.com',source:'Браузер',duration:193,position:30,playing:true},melody:{status:pending?'Слушаю звук Windows (10 секунд)':'Совпадение',online:window.online,count:window.learned},options:opts,idle:false,browserBackground:false,backgroundSound:false,rich:{service:'YouTube',position:pending?0:30,cover:'',label:'',url:''},transport:'',displayID:pending?'':'t1',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question:{},linked:true,status:'OK',accepted:pending?'':title,reason:pending?'Распознавание по мелодии · БЕТА: Анализирую звук, запись пока скрыта':'Музыка · совпал акустический отпечаток',id:'123456789012345678'}
  }
  window.settings=async k=>{if(k==='melodyBeta'){opts.MelodyBeta=!opts.MelodyBeta;if(!opts.MelodyBeta)window.online=false}else if(k==='masterMode')opts.MasterMode=!opts.MasterMode;return ''}
  window.melodyOnline=async token=>{window.online=!!token;window.tokenReceived=token==='mock-token';return token?'Онлайн включено':'Онлайн выключено'}
  window.clearMelody=async()=>{window.learned=0;return 'Локальные отпечатки удалены'}
  window.autoState=async()=>'off';window.readPulseLevel=async()=>[0,0,0,0]
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
  window.uiFailure=async()=>{};window.readMods=async()=>({selected:{},packs:[],warnings:[]})
 })
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Original video title')
 assert.equal(await page.locator('#quickMelody').getAttribute('aria-checked'),'false')
 await page.locator('#quickMelody').click()
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Определяю музыку…')
 assert.match(await page.locator('#quickMelodyStatus').textContent(),/10 секунд/)
 await page.evaluate(()=>window.matched=true)
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Matched by audio')
 await page.locator('#masterMode').click()
 await page.waitForFunction(()=>!document.body.classList.contains('easy'))
 await page.locator('#prefsTab').click()
 assert.equal(await page.locator('#melodyBeta').getAttribute('aria-checked'),'true')
 await page.locator('#melodyDetails summary').click()
 assert.match(await page.locator('#melodyOnlineState').textContent(),/Онлайн выключено/)
 await page.locator('#melodyKey').fill('mock-token')
 assert.equal(await page.locator('#melodyKey').getAttribute('type'),'password')
 await page.locator('#melodyConnect').click()
 await page.waitForFunction(()=>document.getElementById('melodyOnlineState').textContent.includes('Онлайн включено'))
 assert.equal(await page.locator('#melodyKey').inputValue(),'')
 assert.equal(await page.evaluate(()=>window.tokenReceived),true)
 await page.locator('#melodyDisconnect').click()
 await page.waitForFunction(()=>document.getElementById('melodyOnlineState').textContent.includes('Онлайн выключено'))
 await page.locator('#clearMelody').click()
 await page.waitForFunction(()=>document.getElementById('clearMelody').disabled)
 for(const w of [1591,1070,760,390]){
  await page.setViewportSize({width:w,height:810})
  await page.locator('#melodyDetails').scrollIntoViewIfNeeded()
  const stats=await page.evaluate(()=>{
   const section=document.getElementById('melodyDetails').getBoundingClientRect()
   const fields=['melodyKey','melodyConnect','melodyDisconnect','melodyPortal','clearMelody'].map(id=>document.getElementById(id).getBoundingClientRect())
   return {overflow:document.documentElement.scrollWidth>innerWidth+1,contained:fields.every(r=>r.left>=section.left+6&&r.right<=section.right-6)}
  })
  assert.ok(!stats.overflow&&stats.contained,JSON.stringify({w,...stats}))
 }
 await page.locator('#melodyBeta').click()
 await page.waitForFunction(()=>document.getElementById('melodyBeta').getAttribute('aria-checked')==='false')
 assert.ok(await page.locator('#melodyConnect').isDisabled())
 assert.deepEqual(errors,[])
 console.log('PASS: melody toggle and status, optional online consent/key, disconnect, clear fingerprints, 4 responsive sizes, no JS errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
