# Laser Color Picker - local relay
# Serves the desk on port 8765 (this PC, and your iPad on the same Wi-Fi once "Enable iPad access" has been run)
# and forwards its colors to BEYOND as OSC (UDP).
# Nothing to install: runs on the PowerShell that ships with Windows.
# To stop: close this window.

param(
    [int]$Port = 8765,
    [string]$OscHost = '127.0.0.1',
    [int]$OscPort = 12000
)

$ErrorActionPreference = 'Stop'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$page = Join-Path $dir 'picker.html'
$stateFile = Join-Path $dir 'desk-state.json'

$udp = New-Object System.Net.Sockets.UdpClient
$udp.Connect($OscHost, $OscPort)

function Get-OscString([string]$s) {
    $b = [Text.Encoding]::ASCII.GetBytes($s)
    $len = ([math]::Floor($b.Length / 4) + 1) * 4      # null-terminated, padded to 4 bytes
    $out = New-Object byte[] $len
    [Array]::Copy($b, $out, $b.Length)
    return ,$out
}

function Send-OscFloat([string]$address, [double]$value) {
    $f = [BitConverter]::GetBytes([single]$value)
    if ([BitConverter]::IsLittleEndian) { [Array]::Reverse($f) }
    $packet = (Get-OscString $address) + (Get-OscString ',f') + $f
    [void]$udp.Send([byte[]]$packet, $packet.Length)
}

function Send-OscInt([string]$address, [int]$value) {
    $f = [BitConverter]::GetBytes([int32]$value)
    if ([BitConverter]::IsLittleEndian) { [Array]::Reverse($f) }
    $packet = (Get-OscString $address) + (Get-OscString ',i') + $f
    [void]$udp.Send([byte[]]$packet, $packet.Length)
}

function Send-OscNone([string]$address) {
    $packet = (Get-OscString $address) + (Get-OscString ',')
    [void]$udp.Send([byte[]]$packet, $packet.Length)
}

function Send-OscText([string]$address, [string]$text) {
    $packet = (Get-OscString $address) + (Get-OscString ',s') + (Get-OscString $text)
    [void]$udp.Send([byte[]]$packet, $packet.Length)
}

# Stop clicks inside this window from freezing the relay (Windows "QuickEdit" pauses console programs).
try {
    Add-Type -Namespace LCP -Name Con -MemberDefinition @'
[DllImport("kernel32.dll")] public static extern IntPtr GetStdHandle(int h);
[DllImport("kernel32.dll")] public static extern bool GetConsoleMode(IntPtr h, out uint m);
[DllImport("kernel32.dll")] public static extern bool SetConsoleMode(IntPtr h, uint m);
'@
    $h = [LCP.Con]::GetStdHandle(-10); $mode = 0
    [void][LCP.Con]::GetConsoleMode($h, [ref]$mode)
    [void][LCP.Con]::SetConsoleMode($h, (($mode -band (-bnot 0x40)) -bor 0x80))
} catch {}

# Listen on the network (for the iPad) when allowed, otherwise on this PC only.
$lanOk = $true
try {
    $listener = New-Object System.Net.HttpListener
    $listener.Prefixes.Add("http://+:$Port/")
    $listener.Start()
} catch {
    $lanOk = $false
    $listener = New-Object System.Net.HttpListener
    $listener.Prefixes.Add("http://localhost:$Port/")
    $listener.Start()
}
$lanIps = @()
try {
    $lanIps = @(Get-NetIPAddress -AddressFamily IPv4 -ErrorAction Stop |
        Where-Object { $_.IPAddress -notlike '127.*' -and $_.IPAddress -notlike '169.254.*' } |
        ForEach-Object { $_.IPAddress })
} catch {
    $lanIps = @([System.Net.Dns]::GetHostAddresses([System.Net.Dns]::GetHostName()) |
        Where-Object { $_.AddressFamily -eq 'InterNetwork' -and $_.ToString() -notlike '127.*' } | ForEach-Object { $_.ToString() })
}
$ipadUrls = @($lanIps | ForEach-Object { "http://${_}:$Port/" })

Write-Host ""
Write-Host "  Laser Desk relay is running" -ForegroundColor Green
Write-Host "  Picker page : http://localhost:$Port/"
Write-Host "  Sending OSC : ${OscHost}:$OscPort"
if ($lanOk -and $ipadUrls.Count) {
    Write-Host "  iPad        : open Safari and go to" -ForegroundColor Cyan
    $ipadUrls | ForEach-Object { Write-Host "                $_" -ForegroundColor Cyan }
} else {
    Write-Host "  iPad        : not enabled yet - run 'Enable iPad access.bat' once (as administrator)" -ForegroundColor Yellow
}
Write-Host "  Close this window to stop."
Write-Host ""

Send-OscText '/beyond/general/DisplayPopup' 'Color picker connected'

# Open the picker as a clean app window (Edge app mode), or fall back to the default browser.
try { Start-Process 'msedge.exe' "--app=http://localhost:$Port/ --new-window" }
catch { Start-Process "http://localhost:$Port/" }

$script:sent = 0
$lastReport = Get-Date
try {
    while ($listener.IsListening) {
        if (((Get-Date) - $lastReport).TotalSeconds -ge 5 -and $script:sent -gt 0) {
            Write-Host ("  {0:HH:mm:ss}  sent {1} messages to BEYOND" -f (Get-Date), $script:sent)
            $script:sent = 0; $lastReport = Get-Date
        }
        $ctx = $listener.GetContext()
        $req = $ctx.Request
        $res = $ctx.Response
        try {
            $path = $req.Url.AbsolutePath
            if ($req.HttpMethod -eq 'GET' -and ($path -eq '/' -or $path -eq '/index.html')) {
                $bytes = [IO.File]::ReadAllBytes($page)
                $res.ContentType = 'text/html; charset=utf-8'
                $res.OutputStream.Write($bytes, 0, $bytes.Length)
            }
            elseif ($req.HttpMethod -eq 'GET' -and $path -eq '/info') {
                $info = @{ osc = "${OscHost}:$OscPort"; lan = $lanOk; urls = $ipadUrls } | ConvertTo-Json -Compress
                $bytes = [Text.Encoding]::UTF8.GetBytes($info)
                $res.ContentType = 'application/json'
                $res.OutputStream.Write($bytes, 0, $bytes.Length)
            }
            elseif ($req.HttpMethod -eq 'GET' -and $path -eq '/state') {
                if (Test-Path $stateFile) { $bytes = [IO.File]::ReadAllBytes($stateFile) } else { $bytes = [Text.Encoding]::UTF8.GetBytes('{}') }
                $res.ContentType = 'application/json'
                $res.OutputStream.Write($bytes, 0, $bytes.Length)
            }
            elseif ($req.HttpMethod -eq 'POST' -and $path -eq '/state') {
                $reader = New-Object IO.StreamReader($req.InputStream, [Text.Encoding]::UTF8)
                $body = $reader.ReadToEnd(); $reader.Close()
                if ($body.Length -lt 2000000) { [IO.File]::WriteAllText($stateFile, $body, (New-Object Text.UTF8Encoding $false)) }
                $res.StatusCode = 204
            }
            elseif ($req.HttpMethod -eq 'GET' -and $path -eq '/ping') {
                $bytes = [Text.Encoding]::UTF8.GetBytes("ok ${OscHost}:$OscPort")
                $res.OutputStream.Write($bytes, 0, $bytes.Length)
            }
            elseif ($req.HttpMethod -eq 'POST' -and $path -eq '/osc') {
                $reader = New-Object IO.StreamReader($req.InputStream, $req.ContentEncoding)
                $body = $reader.ReadToEnd()
                $reader.Close()
                # Windows PowerShell returns a JSON array as one object; unwrap it into separate messages.
                $msgs = @(ConvertFrom-Json $body | ForEach-Object { $_ })
                foreach ($m in $msgs) {
                    $a = [string]$m.a
                    # Only BEYOND addresses are forwarded.
                    if ($a -like '/b/*' -or $a -like '/beyond/*') {
                        switch ([string]$m.t) {
                            'i'     { Send-OscInt $a ([int]$m.v) }
                            's'     { Send-OscText $a ([string]$m.v) }
                            'n'     { Send-OscNone $a }
                            default { Send-OscFloat $a ([double]$m.v) }
                        }
                        $script:sent++
                    }
                }
                $res.StatusCode = 204
            }
            else { $res.StatusCode = 404 }
        }
        catch {
            Write-Host "  Error: $($_.Exception.Message)" -ForegroundColor Yellow
            $res.StatusCode = 500
        }
        finally { $res.Close() }
    }
}
finally {
    $listener.Stop()
    $udp.Close()
}
