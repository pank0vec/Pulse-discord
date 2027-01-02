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
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:false,VisualStyle:'dots',NoWarnings:true,VideoFilterBeta:false,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[],ActiveCard:''}
  window.testMusic=false
  window.snapshot=async()=>{
   const hidden=opts.VideoFilterBeta&&!window.testMusic
   const title=window.testMusic?'Sample music':'Ordinary video title'
   return {track:hidden?{}:{title,artist:'Sample creator',player:'www.youtube.com',source:'Браузер',duration:180,position:30,playing:true},options:opts,idle:false,browserBackground:false,backgroundSound:false,rich:{service:'YouTube',position:hidden?0:30,cover:'',label:'',url:''},transport:'',displayID:hidden?'':'t1',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[{Player:'Вкладка · www.youtube.com',Title:hidden?'':title,Artist:hidden?'':'Sample creator',State:hidden?'FilteredVideo':'Playing',Kind:'video'}],question:{},linked:true,status:'OK',accepted:hidden?'':title,reason:hidden?'Фильтр видео · БЕТА: Запись не подтверждена как музыка':'',id:'123456789012345678'}
  }
  window.settings=async k=>{if(k==='videoFilterBeta')opts.VideoFilterBeta=!opts.VideoFilterBeta;else if(k==='masterMode')opts.MasterMode=!opts.MasterMode;return ''}
  window.autoState=async()=>'off';window.readPulseLevel=async()=>[0,0,0,0]
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
  window.uiFailure=async()=>{};window.readMods=async()=>({selected:{},packs:[],warnings:[]})
 })
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Ordinary video title')
 assert.equal(await page.locator('#quickVideoFilter').getAttribute('aria-checked'),'false')
 await page.locator('#quickVideoFilter').click();await page.waitForFunction(()=>document.getElementById('song').textContent==='Запись скрыта')
 assert.equal(await page.locator('#quickVideoFilter').getAttribute('aria-checked'),'true')
 assert.match(await page.locator('#easyArtist').textContent(),/Фильтр видео/)
 assert.ok(await page.locator('#ask').isHidden())
 await page.evaluate(()=>window.testMusic=true);await page.waitForFunction(()=>document.getElementById('song').textContent==='Sample music')
 await page.locator('#masterMode').click();await page.waitForFunction(()=>!document.body.classList.contains('easy'))
 await page.locator('#prefsTab').click();assert.equal(await page.locator('#videoFilterBeta').getAttribute('aria-checked'),'true')
 await page.locator('#videoFilterBeta').click();await page.waitForFunction(()=>document.getElementById('videoFilterBeta').getAttribute('aria-checked')==='false')
 await page.evaluate(()=>window.testMusic=false);await page.locator('#mainTab').click();await page.waitForFunction(()=>document.getElementById('song').textContent==='Ordinary video title')
 assert.deepEqual(errors,[])
 console.log('PASS: beta toggle in simple/master, synced state, hidden-video reason, music shown, disable restores legacy, no JS errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
