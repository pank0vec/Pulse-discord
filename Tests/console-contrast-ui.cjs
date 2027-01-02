const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {pathToFileURL}=require('node:url'),{chromium}=require('playwright');
(async()=>{
 const root=path.resolve(__dirname,'../Source/official_scene'),pack=JSON.parse(fs.readFileSync(path.join(root,'mod.json'),'utf8'));
 const scene=Object.fromEntries(Object.entries(pack.mascot.scene).map(([k,v])=>[k,'data:image/png;base64,'+fs.readFileSync(path.join(root,v)).toString('base64')]));
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||undefined,headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});
 try{
 const page=await browser.newPage({viewport:{width:1742,height:1009}});
 const errors=[];page.on('pageerror',e=>errors.push(String(e)));
 await page.addInitScript(({pack,scene})=>{
  const opts={Mode:'windows',MasterMode:true,VisualStyle:'dots',NoWarnings:true,Appearance:{Theme:3,Colors:['','','','#7D7D7D',''],Custom:[]},Muted:{},Skips:[],Cards:[]};
  opts.Appearance.Custom[3]={Enabled:true,BG:'#FFFFFF',Panel:'#000000',Text:'#7D7D7D',Radius:0};
  const sample={Level:'ERROR',Source:'Windows',Text:'Не удалось прочитать кадр медиасеанса',Detail:'Диагностические данные',At:'16:50:55.394'};
  const entries=Array.from({length:22},(_,i)=>i%4===0?{...sample,Level:'WARN',Text:'Ожидание подключения'}:{...sample});
  let modTheme=null;
  window.testPalette=(bg,panel,text)=>{opts.Appearance.Custom[3]={Enabled:true,BG:bg,Panel:panel,Text:text,Radius:0}};
  window.testModTheme=t=>{modTheme=t};
  window.snapshot=async()=>({track:{title:'Пример трека',artist:'Pulse',player:'Windows',source:'Windows',playing:true},options:opts,idle:false,rich:{},transport:'',displayID:'t1',appsList:[],sources:[],question:{},linked:true,status:'OK',id:'123456789012345678'});
  window.settings=async k=>{if(k==='advancedLog')opts.AdvancedLog=!opts.AdvancedLog;return ''};
  window.customTheme=async()=>'';window.saveAppearance=async()=>'';window.readPulseLevel=async()=>[.5,.3,1,0];window.readConsole=async()=>({revision:1,lines:entries,limit:100,partial:false});window.updateStatus=async()=>({message:'',ready:false,running:false,armed:false});window.autoState=async()=>'off';window.uiFailure=async()=>{};
  window.readMods=async()=>({selected:{mascot:'',theme:modTheme?pack.id:'',sideMascot:pack.id,sidesEnabled:true,mascotColors:{}},packs:[pack],warnings:[],mascot:null,sides:{name:pack.name,idle:scene.center,size:180,scene,sceneSettings:{styles:{}}},theme:modTheme});
 },{pack,scene});
 await page.goto(pathToFileURL(path.resolve(__dirname,'../Source/dashboard.html')).href);
 await page.waitForFunction(()=>!document.body.classList.contains('easy')&&document.body.classList.contains('scene-active'));
 await page.locator('#logTab').click();
 await page.waitForFunction(()=>document.querySelectorAll('#output .entry').length===22);
 async function inspect(label){
  const res=await page.evaluate(()=>{
   const rgb=c=>c.match(/[\d.]+/g).slice(0,3).map(Number),lum=c=>rgb(c).map(x=>{x/=255;return x<=.04045?x/12.92:((x+.055)/1.055)**2.4}).reduce((a,x,i)=>a+x*[.2126,.7152,.0722][i],0);
   const colors=(a,b)=>{const x=lum(getComputedStyle(document.querySelector(a)).color),y=lum(getComputedStyle(document.querySelector(b)).backgroundColor);return (Math.max(x,y)+.05)/(Math.min(x,y)+.05)};
   const selectors=[['#pageName','body'],['#modeHint','body'],['#logView>.hint','body'],['#output .msg','#output'],['#output .from','#output'],['#output time','#output'],['#output .badge.ERROR','#output'],['#output .badge.WARN','#output'],['#count','.terminal'],['#search','#search'],['#level','#level'],['#freeze','#freeze'],['#dump','#dump']];
   return {ratios:selectors.map(([a,b])=>[a,colors(a,b)]),fg:getComputedStyle(document.body).color,bg:getComputedStyle(document.body).backgroundColor};
  });
  for(const [sel,ratio] of res.ratios)assert(ratio>=4.49,label+' insufficient contrast for '+sel+': '+ratio);
  console.log(label,res.ratios.map(([sel,r])=>sel+'='+r.toFixed(2)).join(' '));
 }
 await inspect('white page / black panel');
 assert.equal(await page.evaluate(()=>getComputedStyle(document.querySelector('body')).backgroundColor),'rgb(255, 255, 255)');
 assert.equal(await page.evaluate(()=>getComputedStyle(document.querySelector('.terminal')).backgroundColor),'rgb(0, 0, 0)');
 if(process.env.SCENE_PREVIEW_DIR)await page.screenshot({path:path.join(process.env.SCENE_PREVIEW_DIR,'console-light-fixed.png')});
 for(const width of [1742,1440,1366,1280,1070,901,900,760,620,390]){
  await page.setViewportSize({width,height:width===390?620:810});
  await page.waitForTimeout(30);
  const g=await page.evaluate(()=>{const bounds=s=>document.querySelector(s).getBoundingClientRect(),a=bounds('aside'),l=bounds('#sceneLeft'),r=bounds('#sceneRight'),m=bounds('main'),o=bounds('#output');return {aside:[a.left,a.right],left:[l.left,l.right],right:[r.left,r.right],main:[m.left,m.right],output:[o.left,o.right],visible:getComputedStyle(document.querySelector('#sceneLeft')).display!=='none',overflow:document.documentElement.scrollWidth>innerWidth+1}});
  assert(!g.overflow,'horizontal overflow '+width);
  assert(g.aside[0]>=-1&&g.aside[1]<=width+1,'sidebar clipped '+width);
  assert(g.output[0]>=-1&&g.output[1]<=width+1,'console clipped '+width);
  if(g.visible)assert(g.left[0]>=g.aside[1]-1&&g.left[1]<=g.main[0]+1&&g.right[0]>=g.main[1]-1&&g.right[1]<=width+1,'mascots overlap '+width);
  if(width===900&&process.env.SCENE_PREVIEW_DIR)await page.screenshot({path:path.join(process.env.SCENE_PREVIEW_DIR,'console-compact-fixed.png')});
 }
 await page.setViewportSize({width:1742,height:1009});
 await page.evaluate(()=>testPalette('#000000','#FFFFFF','#7D7D7D'));
 await page.waitForFunction(()=>getComputedStyle(document.body).backgroundColor==='rgb(0, 0, 0)');
 await inspect('black page / white panel');
 await page.locator('#logAdvanced').click();await page.waitForFunction(()=>document.querySelector('#logAdvanced').getAttribute('aria-pressed')==='true');
 assert(await page.locator('#output .msg').first().textContent().then(t=>t.includes('Диагностические данные')));
 await inspect('advanced console');
 if(process.env.SCENE_PREVIEW_DIR)await page.screenshot({path:path.join(process.env.SCENE_PREVIEW_DIR,'console-dark-fixed.png')});
 await page.evaluate(async()=>{testModTheme({bg:'#FFFFFF',panel:'#000000',text:'#777777',accent:'#7D7D7D',radius:8});await reloadMods()});
 await page.waitForFunction(()=>getComputedStyle(document.body).backgroundColor==='rgb(255, 255, 255)');
 await inspect('mixed mod theme');
 assert.deepEqual(errors,[]);
 console.log('Console contrast, navigation, side-character placement and responsive layout: PASS');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
