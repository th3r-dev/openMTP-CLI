# omtp

Manage Android files over MTP from the terminal, using the same library as OpenMTP (go-mtpx). macOS only.

## Install with Homebrew

```sh
brew tap th3r-dev/omtp https://github.com/th3r-dev/openMTP-CLI
brew trust --formula th3r-dev/omtp/omtp
brew install th3r-dev/omtp/omtp
```

The formula is `Formula/omtp.rb` in this repository. Homebrew builds `omtp` from the source of the release.

## Build by hand

```sh
brew install go libusb pkgconf
cd ffi/kalam/native
go build -o ~/.local/bin/omtp ./cli
```

On the phone: unlock it and choose **File transfer**. Quit OpenMTP first, because only one program can use the phone at a time. USB debugging is not needed.

If the phone still cannot be opened, macOS's camera service `ptpcamerad` is probably holding it. Stopping it is not enough, because macOS starts it again at once and it takes the phone back. Restart it and pause the new copy:

```sh
pkill -9 -x ptpcamerad; until P=$(pgrep -x ptpcamerad); do sleep 0.05; done; kill -STOP $P
omtp info
kill -CONT $P
```

Run the last line when you are done. The first `omtp` call may print `OpenSession failed ...; attempting reset` and then work. Android emulators cannot be used, because they have no USB MTP.

```sh
omtp info
omtp storages
omtp ls /DCIM
omtp ls -r /Download
omtp pull /DCIM/Camera ~/Downloads
omtp push report.pdf /Download
omtp mkdir /Download/work
omtp rename /Download/report.pdf final.pdf
omtp rm /Download/final.pdf
omtp rm -r /Download/work
omtp --storage 2 ls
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
