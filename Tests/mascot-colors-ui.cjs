const assert=require('node:assert/strict'),path=require('node:path'),fs=require('node:fs')
const {pathToFileURL}=require('node:url')
const {chromium}=require('playwright')
;(async()=>{
 const root=path.resolve(__dirname,'../ModsSDK/example-pulse')
 const image='data:image/png;base64,'+fs.readFileSync(path.join(root,'idle.png')).toString('base64')
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']})
 try{
  const page=await browser.newPage({viewport:{width:1070,height:810}})
  const errors=[];page.on('pageerror',e=>errors.push(String(e)))
  await page.addInitScript(image=>{
   const opts={Mode:'browser',ActiveOnly:false,BackgroundReaction:true,MasterMode:true,VisualStyle:'dots',NoWarnings:true,Appearance:{Theme:1},Muted:{},Skips:[],Cards:[]}
   let selection={mascot:'cat',theme:'',mascotColors:{}},packs=[{api:1,id:'cat',name:'Pulse Cat',version:'1.0',mascot:{idle:'cat.png'}},{api:1,id:'dog',name:'Second mascot',version:'1.0',mascot:{idle:'dog.png'}}]
   window.snapshot=async()=>({track:{title:'Test track',artist:'Pulse',player:'www.youtube.com',source:'Браузер',duration:180,position:45,playing:true},options:opts,idle:false,browserBackground:false,backgroundSound:false,rich:{service:'YouTube',position:45,cover:'',label:'',url:''},transport:'',displayID:'t1',browser:true,browserOn:true,systemOn:true,win:false,meter:true,appsList:[],sources:[],question:{},linked:true,status:'OK',accepted:'',reason:'',id:'123456789012345678'})
   window.readPulseLevel=async()=>[0,0,0,0]
   window.readConsole=async()=>({revision:0,lines:[],limit:100,partial:false})
   window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false})
   window.autoState=async()=>'off';window.uiFailure=async()=>{}
   window.readMods=async()=>({selected:{...selection,mascotColors:{...selection.mascotColors}},packs,warnings:[],mascot:selection.mascot?{name:selection.mascot,idle:image,playing:image,paused:image,beat:image,size:180,reaction:'none',tint:selection.mascotColors[selection.mascot]}:null})
   window.chooseMod=async(kind,id)=>{if(kind==='all'){selection.mascot='';selection.theme=''}else selection[kind]=id;return ''}
   window.setMascotColor=async(id,color)=>{if(color)selection.mascotColors[id]=color;else delete selection.mascotColors[id];return ''}
  },image)
  await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href)
  await page.waitForFunction(()=>!document.body.classList.contains('easy')&&document.getElementById('mascotArt').naturalWidth>0)
  await page.locator('#themeTab').click()
  await page.locator('#apTabCharacters').click()
  await page.locator('#mascotColorTarget').selectOption('cat')
  await page.locator('#mascotColorHex').fill('#00CCAA')
  await page.locator('#mascotColorSave').click()
  await page.waitForFunction(()=>document.getElementById('mascotArt').classList.contains('tinted')&&document.getElementById('mascotColorState').textContent.includes('#00CCAA'))
  const filtered=await page.locator('#mascotArt').evaluate(el=>getComputedStyle(el).filter)
  assert.match(filtered,/mascotTintFilter/)
  const matrix=await page.locator('#mascotTintMatrix').getAttribute('values')
  assert.notEqual(matrix,'1 0 0 0 0 0 1 0 0 0 0 0 1 0 0 0 0 0 1 0')
  if(process.env.PULSE_TEST_SCREENSHOT)await page.screenshot({path:process.env.PULSE_TEST_SCREENSHOT})
  await page.locator('#mascotColorTarget').selectOption('dog')
  await page.locator('#mascotColorHex').fill('#FF4477')
  await page.locator('#mascotColorSave').click()
  await page.waitForFunction(()=>document.getElementById('mascotColorState').textContent.includes('#FF4477'))
  assert.equal(await page.locator('#mascotTintMatrix').getAttribute('values'),matrix,'inactive color changed current character')
  await page.locator('#modsOpen').click()
  await page.locator('#modsMascot').selectOption('dog')
  await page.locator('#modsClose').click()
  await page.waitForFunction(m=>document.getElementById('mascotTintMatrix').getAttribute('values')!==m,matrix)
  await page.locator('#mascotColorTarget').selectOption('dog')
  await page.locator('#mascotColorReset').click()
  await page.waitForFunction(()=>!document.getElementById('mascotArt').classList.contains('tinted'))
  await page.locator('#mascotColorTarget').selectOption('cat')
  assert.equal(await page.locator('#mascotColorHex').inputValue(),'#00CCAA')
  for(const width of [1591,1070,760,390]){
   await page.setViewportSize({width,height:810})
   assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'overflow '+width)
  }
  assert.deepEqual(errors,[])
  console.log('PASS: isolated colors, active/inactive character, reset, theme unaffected, responsive settings, no JS errors')
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)})
