# Flow: omtp

```mermaid
flowchart TD
  A[arguments] --> B{command in table?}
  B -- help --> W[banner and help, exit 0]
  B -- version --> V[omtp and OpenMTP app versions, exit 0, phone untouched]
  B -- no --> U[one-line usage, exit 2]
  B -- yes --> C{flags and argument count valid?}
  C -- no --> U
  C -- yes --> A1{an OpenMTP holds the phone?}
  A1 -- yes --> A3{is it copying?}
  A3 -- yes --> A2[say so, leave it running, exit 1]
  A3 -- no --> A4[quit OpenMTP, say so] --> D
  A1 -- no --> D{phone opens?}
  D -- no, a phone is plugged in --> Y[restart and pause ptpcamerad] --> Z{opens now?}
  Z -- yes --> F
  Z -- no, after 3 tries --> E
  D -- no phone --> E[hint: unlock, File transfer, quit OpenMTP. exit 1]
  D -- yes --> F{storage number exists?}
  F -- no --> X[message, exit 1]
  F -- yes --> G{command}
  G -- info / storages / ls --> H[print]
  G -- pull / push --> I{sources valid, no duplicate names,\ntarget free or -f,\nno file over folder?}
  I -- no --> X
  I -- yes, push --> J[transfer, print each file]
  I -- yes, pull --> R{every phone name is a plain name?}
  R -- no --> X
  R -- yes --> S[download to a temp file] --> T{size matches?}
  T -- no --> X
  T -- yes --> V[rename into place]
  G -- mkdir --> K[create with parents]
  G -- rename --> L{not root, plain name, name free?}
  L -- no --> X
  L -- yes --> M[rename] --> N{new path exists?}
  N -- no --> X
  G -- rm --> O{every path exists, not root,\nfolders have -r?}
  O -- no --> X
  O -- yes --> P[delete] --> Q{gone?}
  Q -- no --> X
```

## Data
See "Where values come from" in [SRS.md](SRS.md).

## Cases
| # | Input | Expected |
|---|---|---|
| C1 | unknown command or option | one-line usage, exit 2 |
| C2 | missing argument | usage, exit 2 |
| C3 | phone cannot open | hint, exit 1 |
| C4 | `--storage 9` | message, exit 1 |
| C5 | `info`, `storages` | model and storage list |
| C6 | `ls`, `ls -r`, `ls` of a missing path, of an empty folder | listing / error / nothing |
| C7 | `push` relative paths, one and many | files on phone |
| C8 | `push` onto an existing name, then with `-f`, a second time | refused, then replaced |
| C9 | `push -f` file over a folder, at top level or nested | refused, folder intact |
| C10 | `push` missing file, symlink, two same names, `.DS_Store` | refused, nothing sent |
| C11 | `pull` to a folder, onto an existing file, then `-f` | copied / refused / replaced |
| C12 | `pull` of `/`, a missing path, to a missing folder | refused |
| C13 | `mkdir` nested, twice | created, no error |
| C14 | `rename` ok, taken name, name with `/`, root, case only | only the first and last work |
| C15 | `rm` file, folder without `-r`, with `-r` | ok / refused / ok |
| C16 | `rm /`, `rm /a/..`, one good and one missing path | refused, nothing deleted |
| C17 | delete or rename that silently does nothing | error, exit 1 |
| C18 | `pull` of a folder holding a name like `../x` or `a/b` | refused, nothing written |
| C19 | `pull -f` that ends short, or two names differing only in case | old file kept, error |
| C20 | `omtp`, `-h`, `--help`, `help`, `rm -h` | banner and help, exit 0, no colour codes when piped |
| C21 | phone held by ptpcamerad, no phone, still busy | paused and opened / left alone / resumed |
| C22 | who holds the phone | the OpenMTP process, or none |
| C24 | OpenMTP has a file of yours open | seen as copying |
| C25 | OpenMTP holds the phone: idle / copying / will not quit | quit and open / left running / exit 1, phone untouched |
| C23 | `-v`, `--version`, `version` | omtp version and installed OpenMTP version or `not installed`, phone not opened |
| C26 | `analyze` report | storage, type, folder, year, largest, could free up, duplicates; 80 columns |
| C27 | `analyze` of a folder, or an empty phone | no apps-and-system line / `No files found` |
| C28 | `analyze`, `analyze /nope`, two paths | report / not on the phone / usage |
| C29 | bulk reply: names, 64-bit sizes, broken data, orphan and looping parents | decoded / refused / left out |
| C30 | `analyze --cached` before and after a scan, a folder, a missing one | message / report without opening the phone |
| C31 | `open` a photo, a `.command` or `.apk`, a folder, a missing file | shown / refused / refused / not on the phone |
| C33 | camera service paused, last command recent / long ago | stays paused / resumed |

## Results

| Cases | Fake phone (`go test ./cli`) | Real app |
|---|---|---|
| C1, C2 | pass | pass: usage, exit 2 |
| C3 | pass | pass: phone held by ptpcamerad, hint, exit 1 |
| C5 `info`, `storages`; C6 missing path | pass | pass on a realme RMX3867 over MTP |
| C7 to C17 (anything that writes) | pass | not run on a real phone |

The contract in `contract_test.go` (parts of C5 to C9, C11 and C14 to C16) also passes over adb on an Android emulator.
Right after boot `/sdcard` can refuse writes, so the adb test waits until a probe file goes through.
It has not been run on tinydroid (the Windows laptop was offline). Over MTP only reading has run; screenshots are in PR #2. Levels and setup: [TESTING.md](TESTING.md).
