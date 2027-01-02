(()=>{
 if(globalThis.pulseStop)return
let last=0,lastState='',pending=null,sending=false
function send(data){
 pending=data
 if(sending)return
 sending=true
 ;(async()=>{
  try{
   while(pending){const next=pending;pending=null;try{await chrome.runtime.sendMessage(next)}catch{}}
  }finally{sending=false}
 })()
}
const onMedia=e=>{
 if(typeof e.detail!=='string'||e.detail.length>4096)return

 try{
 const d=JSON.parse(e.detail)
 d.visible=document.visibilityState!=='hidden'
 const key=JSON.stringify([d.playing,d.ended,d.visible,d.title,d.artist,location.href])
 if(key===lastState&&Date.now()-last<900)return
 last=Date.now();lastState=key
 d.path=location.pathname
 const yt=['youtube.com','www.youtube.com','m.youtube.com'].includes(location.hostname)
 const shorts=yt&&location.pathname.match(/^\/shorts\/([A-Za-z0-9_-]{11})\/?$/)
 d.videoId=shorts?shorts[1]:new URL(location.href).searchParams.get('v')||''
 delete d.category
 if(shorts)d.category='shorts'
 const pageID=yt&&location.pathname==='/watch'?document.querySelector('meta[itemprop="videoId"]')?.content:''
 if(yt&&location.pathname==='/watch'&&/^[A-Za-z0-9_-]{11}$/.test(d.videoId)&&pageID&&pageID!==d.videoId)d.category='pending'
 if(yt&&location.pathname==='/watch'&&/^[A-Za-z0-9_-]{11}$/.test(d.videoId)&&pageID===d.videoId){
  const genre=document.querySelector('meta[itemprop="genre"]')?.content?.trim()||''
  if(/^(music|музыка)$/i.test(genre))d.category='music'
  else if(/^(gaming|education|news & politics|science & technology|sports|игры|образование|спорт|новости и политика)$/i.test(genre))d.category='video'
  else if(/^(howto & style|autos & vehicles|travel & events|pets & animals|nonprofits & activism|comedy|хобби и стиль|авто и транспорт|путешествия и события|животные|юмор)$/i.test(genre))d.category='nonmusic'
 }
 send(d)
 }catch{}
}
 window.addEventListener('pulse-metadata-v1',onMedia)
 globalThis.pulseStop=()=>{
  window.removeEventListener('pulse-metadata-v1',onMedia)
  window.dispatchEvent(new Event('pulse-stop-v2'))
  send({playing:false,ended:true})
  delete globalThis.pulseStop
 }
})()
