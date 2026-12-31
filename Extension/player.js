(()=>{
 let active=false, lastEl=null
 function sample(){
  const m=navigator.mediaSession
  const el=[...document.querySelectorAll('audio,video')].find(x=>!x.paused&&!x.ended&&!x.muted&&x.volume>0)
  const playing=!!el||(!document.querySelector('audio,video')&&m?.playbackState==='playing')
  if(!active&&!playing)return
  const data=m?.metadata
  const yt=/(^|\.)youtube\.com$/.test(location.hostname)
  const bar=yt&&document.querySelector('ytmusic-player-bar')
  const title=data?.title||el?.title||(bar&&bar.querySelector('.title')?.textContent?.trim())||
    (yt&&document.querySelector('ytd-watch-metadata h1, .ytp-title-link')?.textContent?.trim())
  const artist=data?.artist||(bar&&bar.querySelector('.byline a')?.textContent?.trim())||
    (yt&&document.querySelector('ytd-watch-metadata #owner #channel-name a')?.textContent?.trim())||''
  
  const art=[...(data?.artwork||[])].reverse().map(x=>x.src).find(x=>x?.startsWith('https://')&&x.length<=256&&!/[?#]/.test(x))||''
  let kind=el?.tagName==='VIDEO'?'video':el?.tagName==='AUDIO'?'audio':'unknown'
  if(yt&&location.hostname!=='music.youtube.com')kind='video'
  if(yt&&document.querySelector('.ad-showing'))kind='ad'
  if(location.hostname==='open.spotify.com'&&/^\/(episode|show)\//.test(location.pathname))kind='podcast'
  if(el)lastEl=el
  active=!!playing
  window.dispatchEvent(new CustomEvent('pulse-metadata-v1',{detail:JSON.stringify(active?{playing,kind,art,title:title||"",artist,position:el?.currentTime,duration:el?.duration}:{playing:false,position:lastEl?.currentTime})}))
 }
 setInterval(sample,1200)
 document.addEventListener('visibilitychange',sample)
 for(const event of ['playing','pause','seeked','ended']) document.addEventListener(event,sample,true)
 sample()
})()
