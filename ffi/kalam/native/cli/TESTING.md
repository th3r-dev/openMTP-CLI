# Testing openmtp-cli

One contract (`contract_test.go`) runs the same commands against every phone, so the fake stays honest.

| Level | Command, from `ffi/kalam/native` | Proves | Does not prove |
|---|---|---|---|
| Fake phone | `go test ./cli` | command logic and guards | anything about Android or MTP |
| Android over adb | `OPENMTP_ADB=<serial> go test -count=1 -run ContractADB -v ./cli` | the same commands on a real Android file system | `phone.go`, the MTP adapter |
| Real phone over USB | the commands in [README.md](README.md) | `phone.go` and MTP | |

The adb test works in a new `/sdcard/openmtp-cli-test-<number>` folder and removes it afterwards.

## Android emulator

```sh
emulator -avd <name> -read-only -no-window -port 5580
OPENMTP_ADB=emulator-5580 go test -count=1 -run ContractADB -v ./cli
```

## tinydroid

[tinydroid](https://github.com/zhinea/tinydroid) has `adb` but no USB or MTP, so it covers the second level only. It needs a real x86-64 Windows or Linux computer: not macOS, a virtual machine or a container, which also rules out hosted CI runners. Its license is free for personal and solo developer use; a company needs a paid one.

1. On Windows, download the ZIP from its Releases page and check it against `SHA256SUMS` with `Get-FileHash`.
2. Start it with statistics off: `.\tinydroid-v<version>.exe --no-stats`. `adb` listens on port 5555, on that computer only.
3. From the Mac, tunnel to it, then run the contract:

```sh
ssh -N -L 15555:localhost:5555 <windows-host> &
adb connect localhost:15555
OPENMTP_ADB=localhost:15555 go test -count=1 -run ContractADB -v ./cli
```

On Linux, start it with `--adb --no-stats`.
