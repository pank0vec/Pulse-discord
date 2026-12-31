function mediaID(raw,data){
 const u=new URL(raw)
 if(data.path)u.pathname=data.path
 if(['music.youtube.com','www.youtube.com','youtube.com'].includes(u.hostname)&&u.pathname==='/watch')return data.videoId||''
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
 const packet=tab?{playing:!!data.playing&&!!tab.audible&&!tab.mutedInfo?.muted,active:!!tab.active,kind:String(data.kind||'unknown'),art:String(data.art||'').slice(0,256),mediaID:mediaID(s.url,data).slice(0,50),caption:!!data.caption,source:'Браузер',player:new URL(s.url).hostname,tab:tab.id+'-'+s.frameId,title:tab.audible&&!tab.mutedInfo?.muted?String(data.title||'').slice(0,200):'',artist:String(data.artist||'').slice(0,200),position:Number(data.position)||0,duration:Number(data.duration)||0}:{action:data.action,Minutes:data.minutes,ThemeIndex:data.themeIndex,ThemeColor:data.themeColor,decisionID:data.decisionID,title:data.title,artist:data.artist}
 request(packet).then(reply).catch(()=>reply(null))
 return true
})
function request(packet){
 return fetch('http://127.0.0.1:39764/pulse',{method:'POST',headers:{'Content-Type':'application/json','X-Pulse':'1'},body:JSON.stringify(packet),signal:AbortSignal.timeout(2000)}).then(r=>r.json())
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
