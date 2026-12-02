# 将 Git 自带的 diff 加入 PATH，供 Buf 格式化使用
$ErrorActionPreference = 'Stop'

$git = (Get-Command git).Source
$root = Split-Path (Split-Path $git -Parent) -Parent
$gitUsrBin = Join-Path $root 'usr\bin'
$diff = Join-Path $gitUsrBin 'diff.exe'

if (-not (Test-Path -LiteralPath $diff)) {
    throw "未找到 Git diff: $diff"
}

$env:PATH = "$gitUsrBin;$env:PATH"
buf format -w
