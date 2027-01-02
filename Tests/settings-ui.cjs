const assert=require('node:assert/strict')
const path=require('node:path')
const {pathToFileURL}=require('node:url')
const {chromium}=require('playwright')
;(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']})
 try{
 const page=await browser.newPage({viewport:{width:1591,height:1009}})
 const errors=[];page.on('pageerror',e=>errors.push(String(e)))
 await page.addInitScript(()=>{
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:true,VisualStyle:'dots',NoWarnings:true,Appearance:{Theme:3,Colors:['','','','#FFFFFF',''],Custom:[{},{},{},{BG:'#0E1012',Panel:'#171A1D',Text:'#FFFFFF',Radius:5,Enabled:true},{}]},Muted:{},Skips:[],Cards:[],ActiveCard:''}
  window.snapshot=async()=>({track:{},options:opts,idle:true,browserBackground:false,backgroundSound:false,rich:{service:'',cover:'',label:'',url:''},transport:'',displayID:'',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question:{},linked:true,status:'OK',accepted:'',reason:'',id:'123456789012345678'})
  window.autoState=async()=>'off';window.readPulseLevel=async()=>[0,0,0,0]
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'Проверка обновлений выключена',ready:false,running:false,armed:false})
  window.checkUpdates=async()=>'';window.uiFailure=async()=>{}
  window.readMods=async()=>({selected:{},packs:[],warnings:[]})
  window.saveCard=async(id,type,title,state)=>{if(!title)return 'Укажи название и тип карточки';if(id){const c=opts.Cards.find(c=>c.ID===id);Object.assign(c,{Title:title,State:state,Type:type})}else{const c={ID:String(Date.now()),Title:title,State:state,Type:type};opts.Cards.push(c);opts.ActiveCard=c.ID}return ''}
  window.selectCard=async id=>{opts.ActiveCard=id;return ''}
  window.deleteCard=async id=>{opts.Cards=opts.Cards.filter(c=>c.ID!==id);if(opts.ActiveCard===id)opts.ActiveCard='';return ''}
 })
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 await page.waitForFunction(()=>!document.body.classList.contains('easy'))
 await page.locator('#prefsTab').click()
 await page.locator('#prefsView').waitFor()
 await page.waitForFunction(()=>document.getElementById('updateStatus').textContent!=='')
 for(const [w,h] of [[1591,1009],[1070,810],[760,810],[390,800]]){
  await page.setViewportSize({width:w,height:h})
  await page.evaluate(()=>document.querySelector('#cardSelect').closest('section').scrollIntoView({block:'center'}))
  const stats=await page.evaluate(()=>{
   const sel=document.getElementById('cardSelect'), section=sel.closest('section').getBoundingClientRect()
   const update=document.getElementById('checkUpdate').closest('section').getBoundingClientRect()
   const fields=['cardSelect','cardType','cardTitle','cardState','cardSave','cardNew','cardOff','cardDelete'].map(id=>document.getElementById(id).getBoundingClientRect())
   const updateFields=['checkUpdate','armUpdate','updateStatus'].map(id=>document.getElementById(id).getBoundingClientRect())
   const contained=(r,box)=>r.left>=box.left+10&&r.right<=box.right-10&&r.top>=box.top+2&&r.bottom<=box.bottom-2
   const overlap=(a,b)=>a.left<b.right-1&&a.right>b.left+1&&a.top<b.bottom-1&&a.bottom>b.top+1
   return {pageWidth:document.documentElement.scrollWidth,innerWidth,contained:fields.every(r=>contained(r,section))&&updateFields.every(r=>contained(r,update)),overlap:fields.some((r,i)=>fields.slice(i+1).some(q=>overlap(r,q))),sidebarTop:document.querySelector('aside').getBoundingClientRect().top,editor:section.width}
  })
  assert.ok(stats.pageWidth<=stats.innerWidth+1,`horizontal overflow at ${w}: ${JSON.stringify(stats)}`)
  assert.ok(stats.contained,`missing gutters at ${w}: ${JSON.stringify(stats)}`)
  assert.ok(!stats.overlap,`overlap at ${w}`)
  assert.ok(stats.sidebarTop>=-1,`navigation scrolled away at ${w}`)
  console.log(`PASS: settings ${w}×${h}: gutters, fields, no overlap or horizontal overflow, sticky navigation`)
  if(process.env.PULSE_TEST_SCREENSHOT)await page.screenshot({path:process.env.PULSE_TEST_SCREENSHOT.replace('.png',`-${w}.png`)})
 }
 await page.setViewportSize({width:1070,height:810})
 assert.ok(await page.locator('#cardOff').isDisabled());assert.ok(await page.locator('#cardDelete').isDisabled())
 await page.locator('#cardNew').click();await page.locator('#cardTitle').fill('Новая активность');await page.locator('#cardState').fill('Вторая строка');await page.locator('#cardSave').click()
 await page.waitForFunction(()=>document.getElementById('cardSelect').value!=='')
 assert.ok(!await page.locator('#cardOff').isDisabled());assert.ok(!await page.locator('#cardDelete').isDisabled())
 await page.locator('#cardOff').click();await page.waitForFunction(()=>document.getElementById('cardOff').disabled)
 assert.deepEqual(errors,[])
 console.log('PASS: card creation, selection, disabling and no dashboard JavaScript errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
