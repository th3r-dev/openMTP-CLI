# SRS: omtp

## 1. Purpose
Can OpenMTP's MTP library (go-mtpx, used by the Kalam kernel) drive a command-line tool on macOS,
so Android files can be managed without the GUI and without USB debugging?

## 2. Scope
- In: info, storages, ls, pull, push, mkdir, rename, rm.
- Out: GUI changes, packaging and signing, Windows and Linux, move between folders, two phones at once.

## 3. Background
- Kalam (`ffi/kalam/native`) is a C-shared wrapper around go-mtpx; its callbacks are built for Electron.
  A Go command in the same module reuses the pinned library without the FFI layer.
- MTP allows one client per phone.
- go-mtpx behaviour that needs a guard: `DeleteFile` returns nil on errors; `FileExists` can return an
  empty slice with nil error; upload deletes an existing object before sending; relative local paths are
  rooted at `/`; path matching ignores case.

## 4. Functional requirements
- FR-1 shall print the phone model and its storages.
- FR-2 shall list a phone folder, optionally recursively.
- FR-3 shall copy files and folders in both directions, including relative Mac paths.
- FR-4 shall refuse to overwrite anything unless `-f` is given, and never replace a folder with a file.
- FR-5 shall create and rename files and folders.
- FR-6 shall delete files, need `-r` for folders, and never delete the storage root.
- FR-7 shall exit non-zero with a readable message on any failure.
- FR-8 adding one more command shall need one new row in the command table.
- FR-9 shall work without manual steps when macOS's `ptpcamerad` holds the phone: pause it, and resume it 5 minutes after the last command, so the commands in between connect in under a second.
- FR-10 shall show a banner and coloured help for `omtp` and `-h`, plain when piped or with `NO_COLOR`.
- FR-11 shall print its own version and the installed OpenMTP app's version for `-v`, `--version` and `version`, without opening the phone. Assumption: "OpenMTP version" means the installed app, read from its `Info.plist`; the omtp number comes from the build (`dev` when built by hand).
- FR-12 when OpenMTP holds the phone, shall quit it and continue, so the user never has to; while it is copying (it has a file of the user's open), shall leave it running and say so. Assumption: the user prefers closing the app to being asked to close it.
- FR-13 `analyze [phone-path]` shall report, without changing anything: storage use, size by file type, folder and year, the largest files, space that could be freed with how to free it, and possible duplicates, as terminal charts.
- FR-14 `analyze` shall use a fixed number of MTP requests whatever the number of files (`GetObjectPropList`), fall back to one item at a time when that fails, and show the last scan without the phone with `--cached`. Assumption: a terminal report is enough; no HTML or CSV export.
- FR-15 `open <phone-path>` shall copy a photo, video, audio file or document to a temporary folder and open it on the Mac; it shall refuse other types. Assumption: opening in the default app is the preview the user wants.

## 5. Non-functional
No new Go dependency. No change to the Kalam build or the Electron app.

## 6. Assumptions
- The CLI is a Go command in the Kalam module, not a wrapper around the running app.
- libusb comes from Homebrew; this is a local build, not a signed release.
- Storage 1 is the default.
- Team board and subagent council skipped: one agent, one small command.

## 7. Success criteria
Every case in `flow.md` passes on a fake phone, and the same commands work on a real Android phone.

## 8. Council review
Run inline, without subagents.
- Contrarian: a delete or overwrite bug loses photos. Accepted: FR-4 and FR-6 guards.
- First principles: `adb` already does this. It needs USB debugging; MTP does not. Kept.
- Outsider: "/sdcard/..." paths from adb habits will fail. Accepted: the error says paths start at the storage root.
- Expansionist: add `mv` and `--json`. Rejected for now: not asked.
- Executor: build against the fake first, then one scratch folder on the real phone.

## Where values come from
| Value | Source at run time | Default |
|---|---|---|
| storage | `--storage N`, ids read from the phone | 1 |
| phone and Mac paths | arguments | `ls` uses `/` |
| overwrite | `-f` | off |
| recursive | `-r` | off |
| commands | the command table | none |
