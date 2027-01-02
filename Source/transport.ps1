# Receive data only on stdin. Never interpret media properties as code.
[Console]::InputEncoding=[Text.UTF8Encoding]::new($false)
$request=ConvertFrom-Json -InputObject ([Console]::In.ReadToEnd())
function Clean-Field([string]$text){
 $text=(($text.Trim() -replace '\s+',' ') -replace '\p{Cc}','')
 while([Text.Encoding]::UTF8.GetByteCount($text) -gt 120){$text=$text.Substring(0,$text.Length-1)}
 return $text
}
$m=Wait-Result ($manager::RequestAsync()) $manager
$pool=@($m.GetSessions())
if(!$pool.Count){$pool=@($m.GetCurrentSession())}
$target=$null
foreach($s in $pool){
 if(!$s -or (Clean-Field $s.SourceAppUserModelId) -cne $request.Player){continue}
 $media=Wait-Result ($s.TryGetMediaPropertiesAsync()) $props
 if((Clean-Field $media.Title) -cne $request.Title -or (Clean-Field (Get-Artist $media)) -cne $request.Artist){continue}
 if($target){throw 'Ambiguous media session'}
 $target=$s
}
if(!$target){throw 'Session changed'}
$info=$target.GetPlaybackInfo()
$c=$info.Controls
$ok=$false
switch($request.Action){
 'play' {
  if([string]$info.PlaybackStatus -in @('Playing','4')){$ok=$true}
  else{$ok=Wait-Result ($target.TryPlayAsync()) ([bool])}
 }
 'pause' {
  if([string]$info.PlaybackStatus -in @('Paused','5')){$ok=$true}
  else{$ok=Wait-Result ($target.TryPauseAsync()) ([bool])}
 }
 'previous' {$ok=Wait-Result ($target.TrySkipPreviousAsync()) ([bool])}
 'next' {$ok=Wait-Result ($target.TrySkipNextAsync()) ([bool])}
 'stop' {
  if($c.IsStopEnabled){$ok=Wait-Result ($target.TryStopAsync()) ([bool])}
  if(!$ok){
   $paused=([string]$info.PlaybackStatus -in @('Paused','5'))
   if(!$paused){$paused=Wait-Result ($target.TryPauseAsync()) ([bool])}
   if($paused){
    $start=$target.GetTimelineProperties().StartTime.Ticks
    $ok=Wait-Result ($target.TryChangePlaybackPositionAsync([long]$start)) ([bool])
    if(!$ok){[Console]::WriteLine('paused');exit}
   }
  }
 }
 'seek' {
  $line=$target.GetTimelineProperties()
  $tick=$line.StartTime.Ticks+[long]([double]$request.Position*10000000)
  $lo=[Math]::Max($line.StartTime.Ticks,$line.MinSeekTime.Ticks)
  $hi=$line.EndTime.Ticks
  if($line.MaxSeekTime.Ticks -gt $lo){$hi=[Math]::Min($hi,$line.MaxSeekTime.Ticks)}
  if($hi -gt $lo){
   $tick=[Math]::Max($lo,[Math]::Min($hi,$tick))
   $ok=Wait-Result ($target.TryChangePlaybackPositionAsync([long]$tick)) ([bool])
  }
 }
}
if($ok){[Console]::WriteLine('ok')}else{[Console]::WriteLine('unsupported')}
