const assert=require('node:assert/strict')
const path=require('node:path')
const fs=require('node:fs')
const {pathToFileURL}=require('node:url')
const {chromium}=require('playwright')
;(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']})
 try{
 const page=await browser.newPage({viewport:{width:1070,height:810}})
 const errors=[];page.on('pageerror',e=>errors.push(String(e)))
 await page.addInitScript(image=>{
  const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:false,VisualStyle:'dots',NoWarnings:true,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[]}
  let selected={mascot:'',theme:''},packs=[{api:1,id:'cat',name:'Pulse Cat',version:'1.0',mascot:{idle:'cat.png'}},{api:1,id:'violet',name:'Violet',version:'1.0',theme:{bg:'#15101F',panel:'#241A34',text:'#FFFFFF',accent:'#BB88FF',radius:16}}]
  window.testTrack={title:'Test track',artist:'Test artist',player:'www.youtube.com',source:'Браузер',duration:180,position:45,playing:true}
  window.snapshot=async()=>({track:window.testTrack,options:opts,idle:!!window.testPaused,browserBackground:false,backgroundSound:false,rich:{service:'YouTube',position:45,cover:'',label:'',url:''},transport:'',displayID:'t1',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question:{},linked:true,status:'OK',accepted:'',reason:'',id:'123456789012345678'})
  window.settings=async k=>{if(k==='masterMode')opts.MasterMode=!opts.MasterMode;return ''}
  window.readPulseLevel=async()=>[.75,.4,1,.65]
  window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
  window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
  window.uiFailure=async()=>{}
  window.readMods=async()=>({selected:{...selected},packs,warnings:[],mascot:selected.mascot?{name:'Pulse Cat',idle:image,playing:image,paused:image,beat:image,size:140,reaction:'bounce'}:null,theme:selected.theme?packs[1].theme:null})
  window.chooseMod=async(kind,id)=>{if(kind==='all')selected={mascot:'',theme:''};else selected[kind]=id;return ''}
  window.openModsFolder=async()=>true
  window.importMascot=async(name,b64)=>{if(!name||!b64)return 'bad';selected.mascot='cat';return ''}
  window.importModZip=async(b64)=>b64?'':'bad'
 },'data:image/png;base64,'+fs.readFileSync(path.resolve(__dirname,'../Extension/icon128.png')).toString('base64'))
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
 await page.locator('#modsOpen').click()
 await page.locator('#modsMascot option[value="cat"]').waitFor({state:'attached'})
 await page.locator('#modsMascot').selectOption('cat')
 await page.waitForFunction(()=>!document.getElementById('mascotSlot').hidden)
 await page.locator('#modsPalette').selectOption('violet')
 await page.waitForFunction(()=>getComputedStyle(document.documentElement).getPropertyValue('--accent').trim()==='#BB88FF')
 await page.locator('#modsClose').click()
 assert.equal(await page.locator('#mascotSlot').isVisible(),true)
 await page.locator('#masterMode').click()
 await page.waitForFunction(()=>!document.body.classList.contains('easy'))
 assert.equal(await page.locator('#mascotSlot').isVisible(),true)
 if(process.env.PULSE_TEST_SCREENSHOT)await page.screenshot({path:process.env.PULSE_TEST_SCREENSHOT})
 await page.locator('#modsOpen').click();await page.locator('#modsOff').click()
 await page.waitForFunction(()=>document.getElementById('mascotSlot').hidden&&document.getElementById('modsTheme').textContent==='')
 await page.locator('#modsClose').click()
 assert.deepEqual(errors,[])
 console.log('PASS: manager in simple/master, mascot, independent theme selection, disable all, no JS errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
