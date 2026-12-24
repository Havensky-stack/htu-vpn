# Windows: 双击 htu-connect.cmd 运行
$ErrorActionPreference = "Stop"
Write-Host "学号/工号与 VPN 密码只用于本次登录。"
$user = Read-Host "学号/工号"
$sec  = Read-Host "VPN 密码" -AsSecureString
$ptr  = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($sec)
try { $pass = [Runtime.InteropServices.Marshal]::PtrToStringAuto($ptr) }
finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }

$env:EC_USER = $user
$env:EC_PASS = $pass
& "$PSScriptRoot\easierconnect.exe" -server vpn.htu.edu.cn -port 443 -socks-bind 127.0.0.1:1080
Write-Host ""
Read-Host "程序已结束，按回车关闭"
