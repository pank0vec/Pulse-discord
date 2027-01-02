function mediaID(raw,data){
 const u=new URL(raw)
 if(data.path)u.pathname=data.path
 if(['music.youtube.com','www.youtube.com','youtube.com','m.youtube.com'].includes(u.hostname)&&u.pathname==='/watch')return /^[A-Za-z0-9_-]{11}$/.test(data.videoId||'')?data.videoId:''
 if(['www.youtube.com','youtube.com','m.youtube.com'].includes(u.hostname))return new URL(raw).pathname.match(/^\/shorts\/([A-Za-z0-9_-]{11})\/?$/)?.[1]||''
 if(['soundcloud.com','www.soundcloud.com'].includes(u.hostname)&&/^\/[\w-]+\/[\w-]+$/.test(u.pathname))return u.pathname.slice(1)
 if(u.hostname==='open.spotify.com')return u.pathname.match(/^\/track\/([a-zA-Z0-9]{22})\/?$/)?.[1]||''
 if(/^music\.yandex\.(ru|by|kz|com)$/.test(u.hostname)){
  const m=u.pathname.match(/^\/album\/(\d+)\/track\/(\d+)\/?$/)
  if(m)return m[1]+'/'+m[2]
 }
 return ''
}
chrome.runtime.onMessage.addListener((data,s,reply)=>{
 const tab=s.tab
 if(tab?.incognito||tab?.id===undefined&&s.url!==chrome.runtime.getURL('panel.html'))return
 if(tab&&(s.frameId!==0||!s.url?.startsWith('https://')))return
 const playing=!!tab&&!!data.playing&&!tab.mutedInfo?.muted&&(data.hasMedia===true||!!tab.audible)
 const packet=tab?{ended:!!data.ended,playing,active:!!tab.active&&data.visible!==false,kind:String(data.kind||'unknown'),art:String(data.art||'').slice(0,256),mediaID:mediaID(s.url,data).slice(0,140),caption:!!data.caption,source:'Браузер',player:new URL(s.url).hostname,tab:tab.id+'-'+s.frameId,title:playing?String(data.title||'').slice(0,200):'',artist:String(data.artist||'').slice(0,200),position:Number(data.position)||0,duration:Number(data.duration)||0}:{action:data.action,Minutes:data.minutes,ThemeIndex:data.themeIndex,ThemeColor:data.themeColor,decisionID:data.decisionID,title:data.title,artist:data.artist}
 if(tab){
  const page=new URL(s.url),youtube=['youtube.com','www.youtube.com','m.youtube.com'].includes(page.hostname)
  if(youtube&&page.pathname==='/watch'&&['music','video','nonmusic','pending'].includes(data.category)&&packet.mediaID&&packet.mediaID===page.searchParams.get('v'))packet.category=data.category
  if(youtube&&data.category==='shorts'&&packet.mediaID&&page.pathname.match(/^\/shorts\/([A-Za-z0-9_-]{11})\/?$/)?.[1]===packet.mediaID)packet.category='shorts'
  request({action:'ping'}).then(r=>r?.receive?(!r.activeOnly||packet.active||packet.ended?request(packet):request({tab:packet.tab,playing:false,active:false,backgroundPlaying:!!r.backgroundReaction&&packet.playing})):null).then(reply).catch(()=>reply(null))
 }else request(packet).then(reply).catch(()=>reply(null))
 return true
})
async function request(packet){
 const {pair}=await chrome.storage.local.get('pair')
 if(!/^[a-f0-9]{32}$/.test(pair||''))return null
 return fetch('http://127.0.0.1:39764/pulse',{method:'POST',headers:{'Content-Type':'application/json','X-Pulse':'1','X-Pulse-Key':pair},redirect:'error',credentials:'omit',cache:'no-store',body:JSON.stringify(packet),signal:AbortSignal.timeout(2000)}).then(r=>r.ok?r.json():null)
}
function ping(){request({action:'ping'}).catch(()=>{})}
async function start(){
 if(!await chrome.alarms.get('pulse'))await chrome.alarms.create('pulse',{periodInMinutes:0.5})
 ping()
}
chrome.alarms.onAlarm.addListener(ping)
chrome.runtime.onInstalled.addListener(start)
chrome.runtime.onStartup.addListener(start)
start()

chrome.tabs.onRemoved.addListener(id=>request({tab:id+"-0",playing:false,ended:true}).catch(()=>{}))
