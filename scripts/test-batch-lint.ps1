param([string[]]$Files)
if (-not $Files) {
  $Files = @(Get-ChildItem (Join-Path $PSScriptRoot "..\*.bat")) + @(Get-ChildItem (Join-Path $PSScriptRoot "*.bat")) |
    ForEach-Object FullName
}
$fail = 0
foreach ($f in $Files) {
  $i = 0
  foreach ($line in [IO.File]::ReadAllLines($f)) {
    $i++
    $t = $line.Trim()
    if ($t -match '^(rem\b|::)') { continue }
    if ($t -match '^echo\(') { continue }   # echo( is deliberate echo syntax
    if ($t -match '^echo\b' -and $line -match '[()]') {
      Write-Output "FAIL $([IO.Path]::GetFileName($f)):$i echo contains parentheses: $t"
      $fail++
    }
  }
}
if ($fail -gt 0) { Write-Output "FAILURES=$fail"; exit 1 }
Write-Output "batch lint ok: no parentheses in echo lines"
