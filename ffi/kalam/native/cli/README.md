# openmtp-cli

Manage Android files over MTP from the terminal, using the same library as OpenMTP (go-mtpx). macOS only, local build.

```sh
brew install libusb pkgconf
cd ffi/kalam/native
go build -o ~/.local/bin/openmtp-cli ./cli
```

On the phone: unlock it and choose **File transfer**. Quit OpenMTP first, because only one program can use the phone at a time. USB debugging is not needed.

If the phone still cannot be opened, macOS's camera service `ptpcamerad` is probably holding it. Run `killall ptpcamerad` and retry right away; macOS starts it again by itself. Android emulators cannot be used, because they have no USB MTP.

```sh
openmtp-cli info
openmtp-cli storages
openmtp-cli ls /DCIM
openmtp-cli ls -r /Download
openmtp-cli pull /DCIM/Camera ~/Downloads
openmtp-cli push report.pdf /Download
openmtp-cli mkdir /Download/work
openmtp-cli rename /Download/report.pdf final.pdf
openmtp-cli rm /Download/final.pdf
openmtp-cli rm -r /Download/work
openmtp-cli --storage 2 ls
```

Paths on the phone start at the storage root (`/DCIM`, not `/sdcard/DCIM`) and ignore case.

## Before you use `rm` or `-f`

- `rm` is permanent. There is no trash on the phone over MTP.
- `push -f` deletes the old file on the phone before sending the new one. If the transfer fails, the old file is gone.
- `pull -f` overwrites files on the Mac. A failed transfer leaves a partial file.

## Limits

- No move between folders.
- The library skips a file it cannot read the details of, without an error. Check the count after a large `pull`.
- `.DS_Store` files are not copied.

Test with `go test ./cli`; see [TESTING.md](TESTING.md). Design: [SRS.md](SRS.md), [flow.md](flow.md).
