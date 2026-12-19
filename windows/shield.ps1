# Windows PowerShell 5.1. The only IPC is two anonymous pipes. No image files.
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
$null = [Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrResult,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Storage.Streams.InMemoryRandomAccessStream,Windows.Storage.Streams,ContentType=WindowsRuntime]
$null = [Windows.Storage.Streams.DataWriter,Windows.Storage.Streams,ContentType=WindowsRuntime]
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq "AsTask" -and $_.IsGenericMethod -and $_.GetParameters().Length -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq ('IAsyncOperation' + [char]96 + '1')
} | Select-Object -First 1
function Wait-WindowsOperation($operation, [Type]$type) {
  $task = $asTask.MakeGenericMethod($type).Invoke($null,@($operation))
  if (-not $task.Wait(9000)) { throw 'timeout' }
  $task.Result
}
function Get-BrowserHost([int64]$handle) {
  $root = [System.Windows.Automation.AutomationElement]::FromHandle([IntPtr]$handle)
  $filter = New-Object System.Windows.Automation.PropertyCondition(
    [System.Windows.Automation.AutomationElement]::ControlTypeProperty,
    [System.Windows.Automation.ControlType]::Edit)
  $edits = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,$filter)
  foreach ($edit in $edits) {
    if ($edit.Current.IsOffscreen -or $edit.Current.IsPassword) { continue }
    if ($edit.Current.AutomationId -notmatch 'urlbar|address|omnibox' -and
        $edit.Current.Name -notmatch 'address|adresse|URL|地址|网址') { continue }
    $v = $edit.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value
    if ($v -notmatch '^https?://') { $v = 'https://' + $v }
    $u = [Uri]$v
    if ($u.Host.Contains('.')) { return $u.IdnHost }
  }
  return ''
}
$engine = $null
while ($null -ne ($request = [Console]::ReadLine())) {
  $stream = $null
  $bitmap = $null
  $writer = $null
  try {
    $inputData = ConvertFrom-Json -InputObject $request
    $answer = @{ok=$true; hostName=''; lines=@()}
    if ($inputData.Handle) { $answer.hostName = Get-BrowserHost $inputData.Handle }
    if ($inputData.Frame) {
      if (!$engine) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages() }
      if (!$engine) { throw 'language unavailable' }
      $stream = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
      $writer = New-Object Windows.Storage.Streams.DataWriter($stream.GetOutputStreamAt(0))
      $writer.WriteBytes([Convert]::FromBase64String($inputData.Frame))
      $null = Wait-WindowsOperation $writer.StoreAsync() ([uint32])
      $null = $writer.DetachStream()
      $stream.Seek(0)
      $decoder = Wait-WindowsOperation ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
      $bitmap = Wait-WindowsOperation $decoder.GetSoftwareBitmapAsync() ([Windows.Graphics.Imaging.SoftwareBitmap])
      $result = Wait-WindowsOperation $engine.RecognizeAsync($bitmap) ([Windows.Media.Ocr.OcrResult])
      $answer.lines = @(foreach ($line in $result.Lines) {
        $l = $bitmap.PixelWidth; $t = $bitmap.PixelHeight; $r = 0; $b = 0
        foreach ($word in $line.Words) {
          $rect = $word.BoundingRect
          $l = [Math]::Min([double]$l,[double]$rect.X)
          $t = [Math]::Min([double]$t,[double]$rect.Y)
          $r = [Math]::Max([double]$r,[double]($rect.X+$rect.Width))
          $b = [Math]::Max([double]$b,[double]($rect.Y+$rect.Height))
        }
        @{text=$line.Text; left=[int]$l; top=[int]$t; right=[int]$r; bottom=[int]$b}
      })
    }
    [Console]::WriteLine((ConvertTo-Json -InputObject $answer -Compress -Depth 5))
  } catch {
    [Console]::WriteLine('{"ok":false}')
  } finally {
    if ($bitmap) { $bitmap.Dispose() }
    if ($writer) { $writer.Dispose() }
    if ($stream) { $stream.Dispose() }
    $inputData=$null; $request=$null; $result=$null; $answer=$null
  }
}
