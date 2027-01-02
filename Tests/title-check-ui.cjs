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
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:false,VisualStyle:'dots',NoWarnings:true,VideoFilterBeta:false,TitleCheckBeta:false,SongQuestionBeta:false,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[],ActiveCard:''}
  window.answerState='';window.mockID='song-a'
  window.snapshot=async()=>{
   const guarded=opts.TitleCheckBeta||opts.SongQuestionBeta,allowed=window.answerState==='yes'||!guarded
   const question=opts.SongQuestionBeta&&!window.answerState?{ID:window.mockID,Mode:'song',Title:'Luminous Forest',Artist:'Video uploader',Source:'YouTube',Reason:'Нет совпадения'}:{}
   const title='Luminous Forest',reason=allowed?'':opts.SongQuestionBeta?'Подтверждение песни · БЕТА: Жду ответа «Это песня?»':'Проверка названия · БЕТА: Нет совпадения'
   return {track:allowed?{title,artist:'Sample Artist',player:'www.youtube.com',source:'Браузер',duration:193,position:30,playing:true}:{},options:opts,idle:false,browserBackground:false,backgroundSound:false,rich:{service:'YouTube',position:allowed?30:0,cover:'',label:'',url:''},transport:'',displayID:allowed?'t1':'',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question,linked:true,status:'OK',accepted:allowed?title:'',reason,id:'123456789012345678'}
  }
  window.settings=async k=>{const key={titleCheckBeta:'TitleCheckBeta',songQuestionBeta:'SongQuestionBeta',videoFilterBeta:'VideoFilterBeta',masterMode:'MasterMode'}[k];if(key)opts[key]=!opts[key];return ''}
  window.answerTrack=async(id,yes,title,artist)=>{window.answerPayload={id,yes,title,artist};window.answerState=yes?'yes':'no';return ''}
  window.autoState=async()=>'off';window.readPulseLevel=async()=>[0,0,0,0]
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
  window.uiFailure=async()=>{};window.readMods=async()=>({selected:{},packs:[],warnings:[]})
 })
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Luminous Forest')
 await page.locator('#quickTitleCheck').click()
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Запись скрыта')
 assert.equal(await page.locator('#quickVideoFilter').getAttribute('aria-checked'),'false')
 assert.ok(await page.locator('#ask').isHidden())
 await page.locator('#quickSongQuestion').click()
 await page.waitForFunction(()=>!document.getElementById('ask').hidden)
 assert.equal(await page.locator('#questionTitle').textContent(),'Это песня?')
 assert.equal(await page.locator('#yes').textContent(),'Да, пропустить')
 await page.locator('#singer').fill('Correct Artist')
 await page.locator('#yes').click()
 await page.waitForFunction(()=>document.getElementById('song').textContent==='Luminous Forest')
 assert.deepEqual(await page.evaluate(()=>window.answerPayload),{id:'song-a',yes:true,title:'Luminous Forest',artist:'Correct Artist'})
 await page.evaluate(()=>{window.mockID='song-b';window.answerState=''})
 await page.waitForFunction(()=>!document.getElementById('ask').hidden)
 await page.locator('#no').click()
 await page.waitForFunction(()=>document.getElementById('ask').hidden)
 assert.equal(await page.evaluate(()=>window.answerPayload.yes),false)
 await page.locator('#masterMode').click();await page.waitForFunction(()=>!document.body.classList.contains('easy'))
 await page.locator('#prefsTab').click()
 assert.equal(await page.locator('#titleCheckBeta').getAttribute('aria-checked'),'true')
 assert.equal(await page.locator('#songQuestionBeta').getAttribute('aria-checked'),'true')
 await page.locator('#titleCheckBeta').click()
 await page.waitForFunction(()=>document.getElementById('titleCheckBeta').getAttribute('aria-checked')==='false')
 assert.equal(await page.locator('#songQuestionBeta').getAttribute('aria-checked'),'true')
 assert.deepEqual(errors,[])
 // Browser extension prompt labels and actions.
 const popup=await browser.newPage()
 const popupErrors=[];popup.on('pageerror',e=>popupErrors.push(String(e)))
 await popup.addInitScript(()=>{
  window.chrome={runtime:{sendMessage:async msg=>{
   if(msg.action==='yes'||msg.action==='no'){window.lastAction=msg;window.answered=true}
   return {receive:true,track:{},question:window.answered?{}:{ID:'q1',Mode:'song',Title:'Song',Artist:'Artist',Source:'YouTube',Reason:'Unknown'},status:'OK',rich:{},appearance:{Theme:1}}
  }},storage:{local:{get:async()=>({pair:'test'})}}}
 })
 await popup.goto(pathToFileURL(path.resolve(__dirname,'../Extension/panel.html')).href)
 await popup.waitForFunction(()=>document.getElementById('questionTitle').textContent==='Это песня?')
 assert.equal(await popup.locator('#yes').textContent(),'Да, пропустить')
 await popup.locator('#yes').click()
 await popup.waitForFunction(()=>window.lastAction?.action==='yes')
 assert.equal(await popup.evaluate(()=>window.lastAction.decisionID),'q1')
 assert.deepEqual(popupErrors,[])
 console.log('PASS: independent switches, simple/master state, desktop and browser prompt, affirmative and negative actions, no JS errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
