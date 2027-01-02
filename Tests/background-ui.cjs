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
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,BackgroundPrefsV1:true,MasterMode:true,VisualStyle:'dots',NoWarnings:true,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[]}
  const song={title:'Background test song',artist:'Sample artist',player:'www.youtube.com',source:'Браузер',duration:180,position:45,playing:true}
  let levelCalls=0
  window.testState=opts
  window.testLevels=()=>levelCalls
  window.snapshot=async()=>({
   track:opts.ActiveOnly?{}:song,options:opts,idle:false,browserBackground:!opts.ActiveOnly,backgroundSound:opts.BackgroundReaction,
   rich:{service:'YouTube',position:45,cover:'',label:'',url:''},transport:'',displayID:opts.ActiveOnly?'':'t1',
   browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question:{},linked:true,status:'OK',accepted:song.title,reason:'',id:'123456789012345678'
  })
  window.settings=async k=>{if(k==='focus')opts.ActiveOnly=!opts.ActiveOnly;else if(k==='backgroundReaction')opts.BackgroundReaction=!opts.BackgroundReaction;else if(k==='masterMode')opts.MasterMode=!opts.MasterMode;return ''}
  window.readPulseLevel=async()=>{levelCalls++;return [.4,.2,1,.2]}
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
  window.uiFailure=async()=>{}
 })
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 const tracking=page.getByRole('switch',{name:'Фоновое отслеживание трека'})
 const reaction=page.getByRole('switch',{name:'Фоновая реакция на звук'})
 const track=page.locator('#song')
 await tracking.waitFor();await reaction.waitFor()
 await page.waitForFunction(()=>document.querySelector('#song').textContent==='Background test song')
 assert.equal(await tracking.getAttribute('aria-checked'),'true')
 assert.equal(await reaction.getAttribute('aria-checked'),'true')
 const pixels=()=>page.evaluate(()=>{const c=document.querySelector('#wave');const a=c.getContext('2d').getImageData(0,0,c.width,c.height).data;return a.some((v,i)=>i%4===3&&v>0)})
 await page.waitForFunction(()=>window.testLevels()>3)
 assert.equal(await pixels(),true)
 await reaction.click()
 await page.waitForFunction(()=>document.querySelector('#backgroundReaction').getAttribute('aria-checked')==='false')
 assert.equal(await track.textContent(),'Background test song')
 await page.waitForTimeout(250)
 const before=await page.evaluate(()=>window.testLevels())
 await page.waitForTimeout(350)
 assert.equal(await page.evaluate(()=>window.testLevels()),before)
 await tracking.click()
 await page.waitForFunction(()=>document.querySelector('#song').textContent==='Нет данных о треке')
 await reaction.click()
 await page.waitForFunction(b=>window.testLevels()>b+3,before)
 assert.equal(await track.textContent(),'Нет данных о треке')
 assert.equal(await pixels(),true)
 await tracking.click()
 await page.waitForFunction(()=>document.querySelector('#song').textContent==='Background test song')
 await page.locator('#easyMode').click()
 await page.waitForFunction(()=>document.body.classList.contains('easy'))
 assert.equal(await tracking.isVisible(),true);assert.equal(await reaction.isVisible(),true)
 assert.equal(await tracking.getAttribute('aria-checked'),'true');assert.equal(await reaction.getAttribute('aria-checked'),'true')
 assert.equal(await tracking.evaluate(el=>getComputedStyle(el).userSelect),'none')
 assert.deepEqual(errors,[])
 console.log('PASS: actual Chromium dashboard, two switches, independent combinations, canvas pixels, simple/master, no JS errors')
 if(process.env.PULSE_TEST_SCREENSHOT)await page.screenshot({path:process.env.PULSE_TEST_SCREENSHOT})
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
