(()=>{
 window.dispatchEvent(new Event('pulse-stop-v2'))
 const controller=new AbortController()
 const signal=controller.signal
 let active=false, lastEl=null, lastEnded=false, lastHeartbeat=0
 function sample(event){
  if(event?.type==='timeupdate'&&Date.now()-lastHeartbeat<900)return
  lastHeartbeat=Date.now()

  const m=navigator.mediaSession
  const el=[...document.querySelectorAll('audio,video')].find(x=>!x.paused&&!x.ended&&!x.muted&&x.volume>0)
  const playing=!!el||(!document.querySelector('audio,video')&&m?.playbackState==='playing')
  const ended=!!lastEl?.ended
  if(!active&&!playing&&(!ended||lastEnded))return
  const data=m?.metadata
  const yt=/(^|\.)youtube\.com$/.test(location.hostname)
  const bar=yt&&document.querySelector('ytmusic-player-bar')
  // Prefer the current watch page's actual title over stale MediaSession data
  // during YouTube's single-page navigation. Relay also flags mismatched IDs.
  const watch=yt&&location.hostname!=='music.youtube.com'&&location.pathname==='/watch'
  const currentID=watch&&new URL(location.href).searchParams.get('v')
  const pageID=watch&&document.querySelector('meta[itemprop="videoId"]')?.content
  const verifiedPage=watch&&currentID&&pageID===currentID
  const pageTitle=verifiedPage&&document.querySelector('ytd-watch-metadata h1, .ytp-title-link')?.textContent?.trim()
  const pageArtist=verifiedPage&&document.querySelector('ytd-watch-metadata #owner #channel-name a')?.textContent?.trim()
  const title=pageTitle||data?.title||el?.title||(bar&&bar.querySelector('.title')?.textContent?.trim())||
    (yt&&document.querySelector('ytd-watch-metadata h1, .ytp-title-link')?.textContent?.trim())
  const artist=pageArtist||data?.artist||(bar&&bar.querySelector('.byline a')?.textContent?.trim())||
    (yt&&document.querySelector('ytd-watch-metadata #owner #channel-name a')?.textContent?.trim())||''
  
  const art=[...(data?.artwork||[])].reverse().map(x=>x.src).find(x=>x?.startsWith('https://')&&x.length<=256&&!/[?#]/.test(x))||''
  let kind=el?.tagName==='VIDEO'?'video':el?.tagName==='AUDIO'?'audio':'unknown'
  if(yt&&location.hostname!=='music.youtube.com')kind='video'
  if(yt&&document.querySelector('.ad-showing'))kind='ad'
  if(location.hostname==='open.spotify.com'&&/^\/(episode|show)\//.test(location.pathname))kind='podcast'
  if(el)lastEl=el
  active=!!playing
  lastEnded=!active&&!!lastEl?.ended
  window.dispatchEvent(new CustomEvent('pulse-metadata-v1',{detail:JSON.stringify(active?{playing,hasMedia:!!el,kind,art,title:title||"",artist,position:el?.currentTime,duration:el?.duration}:{playing:false,ended:!!lastEl?.ended,position:lastEl?.currentTime})}))
 }
 const timer=setInterval(sample,1200)
 window.addEventListener('pulse-stop-v2',()=>{clearInterval(timer);controller.abort()},{once:true})
 document.addEventListener('visibilitychange',sample,{signal})
 for(const event of ['playing','pause','seeked','ended','timeupdate','volumechange','loadedmetadata','durationchange']) document.addEventListener(event,sample,{capture:true,signal})
 window.addEventListener('pagehide',()=>window.dispatchEvent(new CustomEvent('pulse-metadata-v1',{detail:JSON.stringify({playing:false,ended:true})})),{signal})
 window.addEventListener('pageshow',sample,{signal})
 sample()
})()
