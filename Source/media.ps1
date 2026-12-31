$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$manager=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
$props=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties,Windows.Media.Control,ContentType=WindowsRuntime]
$method=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Length -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' } | Select-Object -First 1
function Wait-Result($op,$type) {
 $task=$method.MakeGenericMethod($type).Invoke($null,@($op))
 if(!$task.Wait(4000)){throw 'timeout'}
 $task.Result
}
$coverKey=''
$cover=''
function Read-Cover($media) {
 try{
  if(!$media.Thumbnail){return ''}
  $streamType=[Windows.Storage.Streams.IRandomAccessStreamWithContentType,Windows.Storage.Streams,ContentType=WindowsRuntime]
  $rdType=[Windows.Storage.Streams.DataReader,Windows.Storage.Streams,ContentType=WindowsRuntime]
  $stream=Wait-Result ($media.Thumbnail.OpenReadAsync()) $streamType
  try{
   if($stream.Size -le 0 -or $stream.Size -gt 524288){return ''}
   $size=[uint32]$stream.Size
   $rd=$rdType::new($stream.GetInputStreamAt(0))
   try{
    $count=Wait-Result ($rd.LoadAsync($size)) ([uint32])
    $bytes=New-Object 'byte[]' $count
    $rd.ReadBytes($bytes)
    if($bytes[0] -eq 255 -and $bytes[1] -eq 216){$format='jpeg'}
    elseif($bytes[0] -eq 137 -and $bytes[1] -eq 80){$format='png'}
    else{return ''}
    return 'data:image/'+$format+';base64,'+[Convert]::ToBase64String($bytes)
   }finally{$rd.Dispose()}
  }finally{$stream.Dispose()}
 }catch{return ''}
}
$m=Wait-Result ($manager::RequestAsync()) $manager
while(Get-Process -Id $ownerId -ErrorAction SilentlyContinue){
 $list=@()
 $row=@{}
 $first=$m.GetCurrentSession()
 $sessions=@($m.GetSessions() | Sort-Object -Property @{Expression={if($first -and $_.SourceAppUserModelId -eq $first.SourceAppUserModelId){0}else{1}}})
 foreach($s in $sessions){
  if(!$s){continue}
  $app=$s.SourceAppUserModelId
  $state='Unknown'
  $title=''
  $artist=''
  $kind=''
  try{
   $state=$s.GetPlaybackInfo().PlaybackStatus.ToString()
   if($state -eq 'Playing' -or $state -eq 'Paused'){
    $p=Wait-Result ($s.TryGetMediaPropertiesAsync()) $props
    $title=$p.Title
    $artist=$p.Artist
    $kind=([string]$p.PlaybackType).ToLowerInvariant()
   }
  }catch{$state='Error'}
  $item=@{player=$app;state=$state;title=$title;artist=$artist;kind=$kind}
  if(($state -eq 'Playing' -or $state -eq 'Paused') -and $title){
   try{
    $t=$s.GetTimelineProperties()
    $item.duration=$t.EndTime.TotalSeconds
    $item.position=$t.Position.TotalSeconds
    if($state -eq 'Playing'){$item.position+=[Math]::Max(0,([DateTimeOffset]::Now-$t.LastUpdatedTime).TotalSeconds)}
   }catch{}
   if($state -eq 'Playing' -and !$row.title){
    $row=$item.Clone();$row.source='Windows'
    $key=$app+'|'+$title+'|'+$artist
    if($coverKey -ne $key){$cover=Read-Cover $p;$coverKey=$key}
    $row.thumbnail=$cover
   }
  }
  $list+=$item
 }
 $row.sessions=$list
 [Console]::WriteLine(($row|ConvertTo-Json -Depth 4 -Compress))
 Start-Sleep -Seconds 2
}
