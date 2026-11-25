param([string]$Helper = (Join-Path $PSScriptRoot "_appport.bat"))

$cases = @(
  @{ Name="no .env"; Content=$null; Expect="8090" },
  @{ Name="plain"; Content="APP_PORT=8091`n"; Expect="8091" },
  @{ Name="CRLF"; Content="APP_PORT=8092`r`n"; Expect="8092" },
  @{ Name="trailing spaces"; Content="APP_PORT=8093   `n"; Expect="8093" },
  @{ Name="spaces around ="; Content="APP_PORT = 8094`n"; Expect="8094" },
  @{ Name="single quotes"; Content="APP_PORT='8095'`n"; Expect="8095" },
  @{ Name="double quotes"; Content="APP_PORT=`"8096`"`n"; Expect="8096" },
  @{ Name="indented"; Content="   APP_PORT=8097`n"; Expect="8097" },
  @{ Name="blank value"; Content="APP_PORT=`n"; Expect="8090" },
  @{ Name="spaces value"; Content="APP_PORT=   `n"; Expect="8090" },
  @{ Name="quoted empty"; Content="APP_PORT=`"`"`n"; Expect="8090" },
  @{ Name="single-quoted empty"; Content="APP_PORT=''`n"; Expect="8090" },
  @{ Name="duplicate first wins"; Content="APP_PORT=8098`nAPP_PORT=9000`n"; Expect="8098" },
  @{ Name="other lines"; Content="APP_ENV=local`nAPP_PORT=8099`n"; Expect="8099" },
  @{ Name="non-numeric"; Content="APP_PORT=abc`n"; Fail=$true },
  @{ Name="out of range"; Content="APP_PORT=70000`n"; Fail=$true },
  @{ Name="zero"; Content="APP_PORT=0`n"; Fail=$true },
  @{ Name="too many digits"; Content="APP_PORT=123456`n"; Fail=$true }
)

$wrapper = @'
@echo off
cd /d "%~dp0"
call "%~dp0_appport.bat"
if errorlevel 1 exit /b 7
echo RESULT=%APP_PORT%
'@

$fail = 0
foreach ($c in $cases) {
  $dir = Join-Path $env:TEMP ("appport-" + [guid]::NewGuid().ToString("N"))
  New-Item -ItemType Directory -Path $dir | Out-Null
  Copy-Item $Helper (Join-Path $dir "_appport.bat")
  if ($null -ne $c.Content) { [IO.File]::WriteAllText((Join-Path $dir ".env"), $c.Content) }
  [IO.File]::WriteAllText((Join-Path $dir "run.bat"), $wrapper)
  $out = (& cmd /c "`"$dir\run.bat`"" 2>&1) -join "`n"
  $code = $LASTEXITCODE
  if ($c.Fail) {
    if ($code -ne 7) { Write-Output "FAIL [$($c.Name)] expected abort, got exit=$code out=$out"; $fail++ }
    else { Write-Output "ok   [$($c.Name)] aborted" }
  } else {
    if ($code -ne 0 -or $out -notmatch [regex]::Escape("RESULT=$($c.Expect)")) { Write-Output "FAIL [$($c.Name)] expected $($c.Expect), exit=$code out=$out"; $fail++ }
    else { Write-Output "ok   [$($c.Name)] -> $($c.Expect)" }
  }
  Remove-Item -Recurse -Force $dir
}
if ($fail -gt 0) { Write-Output "FAILURES=$fail"; exit 1 }
Write-Output "all appport cases passed"
