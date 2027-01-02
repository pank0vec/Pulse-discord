$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$manager=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
$props=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties,Windows.Media.Control,ContentType=WindowsRuntime]
$method=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Length -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' } | Select-Object -First 1
if(!$method){throw 'WinRT AsTask unavailable'}
function Write-PulseIssue($step,$failure) {
 [Console]::Error.WriteLine(('{0} | {1} | HRESULT {2} | {3}' -f $step,$failure.Exception.GetType().Name,$failure.Exception.HResult,$failure.Exception.Message))
}
function Wait-Result($op,$type) {
 $task=$method.MakeGenericMethod($type).Invoke($null,@($op))
 if(!$task.Wait(3500)){throw 'WinRT timeout'}
 $task.Result
}
function Get-Artist($media) {
 if([string]::IsNullOrWhiteSpace($media.Artist)){return [string]$media.AlbumArtist}
 return [string]$media.Artist
}
function Emit-Frame($frame) {
 [Console]::WriteLine((ConvertTo-Json -InputObject $frame -Depth 6 -Compress))
}
$coverKey=''
$cover=''
function Read-Cover($media) {
 try{
  if(!$media -or !$media.Thumbnail){return ''}
  $streamType=[Windows.Storage.Streams.IRandomAccessStreamWithContentType,Windows.Storage.Streams,ContentType=WindowsRuntime]
  $rdType=[Windows.Storage.Streams.DataReader,Windows.Storage.Streams,ContentType=WindowsRuntime]
  $stream=Wait-Result ($media.Thumbnail.OpenReadAsync()) $streamType
  try{
   if($stream.Size -le 0 -or $stream.Size -gt 524288){return ''}
   $size=[uint32]$stream.Size
   $rd=$rdType::new($stream.GetInputStreamAt(0))
   try{
    $count=Wait-Result ($rd.LoadAsync($size)) ([uint32])
    if($count -lt 2){return ''}
    $bytes=New-Object 'byte[]' $count
    $rd.ReadBytes($bytes)
    if($bytes[0] -eq 255 -and $bytes[1] -eq 216){$format='jpeg'}
    elseif($bytes[0] -eq 137 -and $bytes[1] -eq 80){$format='png'}
    else{return ''}
    return 'data:image/'+$format+';base64,'+[Convert]::ToBase64String($bytes)
   }finally{$rd.Dispose()}
  }finally{$stream.Dispose()}
 }catch{Write-PulseIssue 'Thumbnail' $_;return ''}
}
function Read-Session($session,[bool]$current) {
 if(!$session){return $null}
 $item=@{player='';state='Unknown';title='';artist='';kind='';current=$current;position=0;duration=0}
 $media=$null
 try{$item.player=[string]$session.SourceAppUserModelId}catch{Write-PulseIssue 'SourceAppUserModelId' $_}
 try{
  $state=[string]$session.GetPlaybackInfo().PlaybackStatus
  $item.state=@{'0'='Closed';'1'='Opened';'2'='Changing';'3'='Stopped';'4'='Playing';'5'='Paused'}[$state]
  if(!$item.state){$item.state=$state}
  if(!$item.state){$item.state='Unknown'}
 }catch{Write-PulseIssue 'GetPlaybackInfo' $_}
 # Read media properties even when the browser transiently reports Unknown.
 # A paused/stopped session is not published as playing.
 if($item.state -notin @('Stopped','Closed')){
  try{
   $media=Wait-Result ($session.TryGetMediaPropertiesAsync()) $props
   if($media){
    $item.title=[string]$media.Title
    $item.artist=Get-Artist $media
    $kind=([string]$media.PlaybackType).ToLowerInvariant()
    $item.kind=@{'0'='unknown';'1'='music';'2'='video';'3'='image'}[$kind]
    if(!$item.kind){$item.kind=$kind}
   }
  }catch{Write-PulseIssue 'TryGetMediaPropertiesAsync' $_}
 }
 if($item.title){
  try{
   $timeline=$session.GetTimelineProperties()
   $start=$timeline.StartTime.TotalSeconds
   $item.duration=[Math]::Max(0,$timeline.EndTime.TotalSeconds-$start)
   $item.position=[Math]::Max(0,$timeline.Position.TotalSeconds-$start)
   if($item.state -eq 'Playing' -and $timeline.LastUpdatedTime.Year -gt 2000){
    $item.position+=[Math]::Max(0,([DateTimeOffset]::Now-$timeline.LastUpdatedTime).TotalSeconds)
   }
   if($item.duration -gt 0){$item.position=[Math]::Min($item.position,$item.duration)}
  }catch{Write-PulseIssue 'GetTimelineProperties' $_}
 }
 return @{item=$item;media=$media}
}
function Make-Frame($items,$record) {
 $row=@{sessions=@($items);monitorOK=$true}
 if($record){
  $item=$record.item
  foreach($key in $item.Keys){$row[$key]=$item[$key]}
  $row.source='Windows'
  $row.playing=$true
  $key=$item.player+'|'+$item.title+'|'+$item.artist
  if($script:coverKey -ne $key){$script:cover=Read-Cover $record.media;$script:coverKey=$key}
  $row.thumbnail=$script:cover
 }
 return $row
}
$m=$null
while(Get-Process -Id $ownerId -ErrorAction SilentlyContinue){
 try{
  if(!$m){$m=Wait-Result ($manager::RequestAsync()) $manager}
  $first=$null
  $other=@()
  $firstOK=$false
  $listOK=$false
  try{$first=$m.GetCurrentSession();$firstOK=$true}catch{Write-PulseIssue 'GetCurrentSession' $_}
  try{$other=@($m.GetSessions());$listOK=$true}catch{Write-PulseIssue 'GetSessions' $_}
  if(!$firstOK -and !$listOK){throw 'Media session manager disconnected'}
  $list=@()
  $seen=@{}
  $selected=$null
  # The OS-selected media card is read directly, even if GetSessions is empty.
  if($first){
   $record=Read-Session $first $true
   if($record){
    $item=$record.item
    $key=$item.player+'|'+$item.title+'|'+$item.artist+'|'+$item.state
    $seen[$key]=$true
    $list+=@($item)
    if($item.state -eq 'Playing' -and $item.title){$selected=$record}
   }
  }
  # Publish the current card immediately; another slow session must not block it.
  if($selected){$early=Make-Frame $list $selected;$early.partial=$true;Emit-Frame $early}
  foreach($session in $other){
   if(!$session){continue}
   $record=Read-Session $session $false
   if(!$record){continue}
   $item=$record.item
   $key=$item.player+'|'+$item.title+'|'+$item.artist+'|'+$item.state
   if($seen.ContainsKey($key)){continue}
   $seen[$key]=$true
   $list+=@($item)
   if(!$selected -and $item.state -eq 'Playing' -and $item.title){$selected=$record}
  }
  Emit-Frame (Make-Frame $list $selected)
 }catch{
  Write-PulseIssue 'GSMTC' $_
  $m=$null
  Emit-Frame @{sessions=@();monitorOK=$false;monitorError='GSMTC недоступен. Повтор подключения.'}
 }
 Start-Sleep -Milliseconds 1200
}
