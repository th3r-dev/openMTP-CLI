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

On the phone: unlock it and choose **File transfer**. Only one program can use the phone at a time, so if OpenMTP holds it, `omtp` closes OpenMTP first. It leaves the app running while it is copying files. USB debugging is not needed.

No setup is needed. If macOS's camera service `ptpcamerad` is holding the phone, `omtp` restarts and pauses it, and resumes it 5 minutes after your last command (a small background shell does that, even if `omtp` is killed). Photos and Image Capture cannot see cameras or phones during that time. Resuming it right away would make it read the whole phone again, and the next command would wait about 20 seconds. The first command after a break can still take up to half a minute; `omtp` says it is waiting. Android emulators cannot be used, because they have no USB MTP.

Run `omtp` or `omtp -h` for the help screen, and `omtp -v` for the `omtp` and OpenMTP app versions. Colour is off when the output is not a terminal or when `NO_COLOR` is set.

`omtp open <phone-path>` copies a photo, video, audio file or document to a temporary folder and opens it in your Mac's usual app. Other file types are not opened, because some of them can run code.

`omtp analyze [phone-path]` charts what fills the phone: storage use, size by file type, folder and year, the largest files, space you could free and possible duplicates. It only reads. It asks the phone for all files in bulk, so a phone with 89,000 items takes about a minute; a phone without that feature is read one item at a time, which takes several minutes. `omtp analyze --cached [phone-path]` shows the last scan at once, without the phone. The scan, with your file names, is kept in `~/Library/Caches/omtp`.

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
