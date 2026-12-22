# FlowCap

Limit download and upload speeds for all apps on one Windows network adapter. For each direction, choose a fixed limit or let FlowCap pick a new one every second within your range.

[Download for Windows x64](https://github.com/earendel-dev/flowcap/releases/latest/download/FlowCap-windows-x64.zip) · [Report a bug](https://github.com/earendel-dev/bug-reports/issues/new?template=bug.yml&application=flowcap)

Extract the ZIP, run `FlowCap.exe` and select an adapter. Enter a speed in Mbps (**0** for unlimited) or check **Random limit** and set a range (0.001–1,000 Mbps). Click **Enable limits** to start and **Remove limits** to stop.

**Requires Windows 10 or 11 x64 and administrator approval.** The driver and DLL are included. [Official WinDivert 2.2.2-A download](https://github.com/basil00/WinDivert/releases/download/v2.2.2/WinDivert-2.2.2-A.zip)

**Why antivirus may flag WinDivert**

WinDivert lets applications intercept and modify network packets. Malware can misuse this capability, so antivirus tools may classify even the official signed driver as potentially unwanted. [Driver source and license](https://github.com/basil00/WinDivert/tree/v2.2.2)
