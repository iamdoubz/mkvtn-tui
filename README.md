<p align="center">
  <img src="docs/imgs/mkvtn.png" alt="A radio turntable spinning with eq bands bouncing up and down to the rhythm of the beat">
</p>

# mkvtn-tui

`mkvtn` is a headless CLI and TUI for MKVToolNix v88 and newer. It runs `mkvmerge`, `mkvpropedit` and `mkvextract` directly, so you don't need `mkvtoolnix-gui`. It builds to a single static binary for Linux and Windows, and the TUI works over SSH.

![clidj tui](docs/imgs/tui.png)

## Requirements

- **MKVToolNix v88 or newer**, the command-line tools only.
  - Linux: your distribution's package may be older than v88 (for example, Ubuntu 22.04 ships an older version). If so, add the official MKVToolNix repository: <https://mkvtoolnix.download/downloads.html>. On Debian and Ubuntu, the `mkvtoolnix` package has no GUI.
  - Windows: use the normal installer or the portable 7z archive.
- **Go 1.26.12 or newer**, needed only to compile. Earlier versions have known security vulnerabilities. Get Go from <https://go.dev/dl/>; distribution packages are often too old (Ubuntu 22.04's `golang` is 1.18). With an older Go 1.21+ installed, `go build` downloads 1.26.12 by itself, unless `GOTOOLCHAIN=local` is set.

`mkvtn` finds the MKVToolNix tools in this order:

1. The directory in `MKVTOOLNIX_DIR`, if set.
2. `PATH`.
3. On Windows, `C:\Program Files\MKVToolNix`, then `C:\Program Files (x86)\MKVToolNix`.

Every command checks `mkvmerge --version` first and refuses to run with anything older than v88.

## Installing a release

Ready-made binaries for Linux and Windows (x86-64 and ARM64) are on the [releases page](https://git.dou.bet/iamdoubz/mkvtn-tui/releases). You don't need Go to use them, only MKVToolNix (see [Requirements](#requirements)).

Each release has one archive per platform, plus a checksum file:

| Platform | File |
|---|---|
| Linux x86-64 | `mkvtn-tui_<version>_linux_amd64.tar.gz` |
| Linux ARM64 | `mkvtn-tui_<version>_linux_arm64.tar.gz` |
| Windows x86-64 | `mkvtn-tui_<version>_windows_amd64.zip` |
| Windows ARM64 | `mkvtn-tui_<version>_windows_arm64.zip` |
| All | `mkvtn-tui_<version>_checksums.txt` (SHA-256) |

Each archive contains the `mkvtn` binary (`mkvtn.exe` on Windows), `README.md` and `LICENSE`. The binary is self-contained: there's nothing else to install.

The commands below always fetch the latest release. To update later, run them again: they replace the old binary.

### Linux

```sh
URL=$(curl -sLo /dev/null -w '%{url_effective}' https://git.dou.bet/iamdoubz/mkvtn-tui/releases/latest)
VERSION=${URL##*/v}
case $(uname -m) in x86_64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; esac
BASE=https://git.dou.bet/iamdoubz/mkvtn-tui/releases/download/v$VERSION
FILE=mkvtn-tui_${VERSION}_linux_${ARCH}.tar.gz

cd "$(mktemp -d)"
curl -fsSLO "$BASE/$FILE"
curl -fsSLO "$BASE/mkvtn-tui_${VERSION}_checksums.txt"
sha256sum --ignore-missing -c "mkvtn-tui_${VERSION}_checksums.txt"   # must print "OK"
tar -xzf "$FILE" mkvtn
sudo install -m 755 mkvtn /usr/local/bin/mkvtn
mkvtn version
```

To install without `sudo`, use `install -m 755 mkvtn ~/.local/bin/mkvtn` instead. Make sure `~/.local/bin` is on your `PATH`.

**Uninstall:** `sudo rm /usr/local/bin/mkvtn`

### Windows (PowerShell)

This installs to `%LOCALAPPDATA%\Programs\mkvtn` and adds that folder to your user `PATH`. It doesn't need administrator rights.

```powershell
$ProgressPreference = 'SilentlyContinue'
$repo = "https://git.dou.bet/iamdoubz/mkvtn-tui"
$v = (Invoke-RestMethod "https://git.dou.bet/api/v1/repos/iamdoubz/mkvtn-tui/releases/latest").tag_name.TrimStart('v')
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$zip = "mkvtn-tui_${v}_windows_$arch.zip"

Set-Location (New-Item -ItemType Directory "$env:TEMP\mkvtn-install" -Force)
Invoke-WebRequest "$repo/releases/download/v$v/$zip" -OutFile $zip -UseBasicParsing
Invoke-WebRequest "$repo/releases/download/v$v/mkvtn-tui_${v}_checksums.txt" -OutFile checksums.txt -UseBasicParsing
$want = ((Select-String -Path checksums.txt -SimpleMatch $zip).Line -split '\s+')[0]
if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $want) { throw "Checksum mismatch: do not use $zip" }

$dest = "$env:LOCALAPPDATA\Programs\mkvtn"
Expand-Archive $zip $dest -Force
$path = [Environment]::GetEnvironmentVariable('Path', 'User')
if ($path -notlike "*$dest*") { [Environment]::SetEnvironmentVariable('Path', "$path;$dest", 'User') }
& "$dest\mkvtn.exe" version
```

Open a new terminal afterwards so it picks up the new `PATH`; then `mkvtn` works from anywhere.

**Uninstall:** delete `%LOCALAPPDATA%\Programs\mkvtn` and remove it from your user `PATH` (*Settings → System → About → Advanced system settings → Environment Variables*).

### Manual download

On the [releases page](https://git.dou.bet/iamdoubz/mkvtn-tui/releases), download the archive for your platform and unpack it. Put `mkvtn` or `mkvtn.exe` in any folder on your `PATH`.

To verify the download, compare its SHA-256 hash with the matching line in the checksums file. On Linux, use `sha256sum FILE`; in PowerShell, `Get-FileHash FILE`.

## Compiling

### Get the source

```sh
git clone https://git.dou.bet/iamdoubz/mkvtn-tui.git
cd mkvtn-tui
```

### Build for the current machine

The `-o` flag sets the binary name. Without it, Go names the binary `mkvtn-tui` after the module.

Linux:

```sh
CGO_ENABLED=0 go build -o mkvtn .
./mkvtn version
```

Windows (PowerShell):

```powershell
$env:CGO_ENABLED = "0"
go build -o mkvtn.exe .
.\mkvtn.exe version
```

`CGO_ENABLED=0` produces a fully static binary with no libc dependency, so a Linux build runs on any distribution. The first build downloads the Go dependencies listed in `go.sum`.

### Cross-compile

You can build a binary for either OS from either OS. Set `GOOS` and `GOARCH`:

| Target | `GOOS` | `GOARCH` | Output |
|---|---|---|---|
| Linux x86-64 | `linux` | `amd64` | `mkvtn` |
| Linux ARM64 (e.g. Raspberry Pi 4/5) | `linux` | `arm64` | `mkvtn` |
| Windows x86-64 | `windows` | `amd64` | `mkvtn.exe` |
| Windows ARM64 | `windows` | `arm64` | `mkvtn.exe` |

From Linux, or Git Bash on Windows:

```sh
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o dist/mkvtn-linux-amd64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o dist/mkvtn-windows-amd64.exe .
```

From PowerShell:

```powershell
$env:CGO_ENABLED = "0"; $env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -o dist/mkvtn-linux-amd64 .
Remove-Item Env:GOOS, Env:GOARCH   # back to building for this machine
```

### Install into your Go bin directory

```sh
go install .
```

This puts the binary in `$(go env GOPATH)/bin` under the name `mkvtn-tui`. Rename it, or alias it to `mkvtn`.

### Run the tests

```sh
go vet ./...
go test ./...
```

The tests check how MKVToolNix output is parsed and which arguments are built. They don't need MKVToolNix installed.

### Releases (GoReleaser)

`.goreleaser.yaml` builds Linux and Windows binaries for amd64 and arm64. It packs Linux builds as `.tar.gz` and Windows builds as `.zip`, writes `checksums.txt`, and publishes them as a release on <https://git.dou.bet>.

**Automatic (normal way):** push a version tag. The Gitea Actions workflow in `.gitea/workflows/release.yaml` builds and publishes the release.

```sh
git tag v0.1.0
git push origin v0.1.0
```

This needs a repository secret named `RELEASE_TOKEN` holding a Gitea token with *write* access to repositories. Create the token under *Settings → Applications*, then add the secret under the repository's *Settings → Actions → Secrets*.

**By hand, from your own machine:** put the same token in `~/.config/goreleaser/gitea_token` (or the `GITEA_TOKEN` environment variable), check out the tag, then run:

```sh
goreleaser release --clean              # publish a release from the checked-out tag
goreleaser build --snapshot --clean     # just build into dist/, no tag or token needed
```

GoReleaser refuses to release from a working tree with uncommitted changes.

**Version numbers:** you don't set them anywhere in the code. Go stamps the git tag into every binary it builds, and `mkvtn version` prints it. A build exactly on tag `v0.1.0` reports `v0.1.0`. Any other build reports a pseudo-version containing the commit date and hash, with `+dirty` if there were uncommitted changes.

## Commands

```
mkvtn [tui] [FILE]
mkvtn info [--json] FILE
mkvtn edit FILE [track opts] [drop opts]
mkvtn remux FILE -o OUT [--drop IDS] [track opts] [drop opts] [-f]
mkvtn extract FILE ID... [-d DIR] [-f]
mkvtn version
mkvtn help
```

**Conventions:**
- Flags can go before or after `FILE`.
- Track IDs are mkvmerge's 0-based track IDs. Attachment IDs are mkvmerge's 1-based attachment IDs. `mkvtn info` shows both.
- The exit code is `0` on success and `1` on any error. Warnings from MKVToolNix are printed but don't fail the command.
- Nothing ever overwrites the input file. Existing output files are only overwritten with `-f`.
- Pressing Ctrl+C during a long-running command stops the MKVToolNix process.

### Track options

`edit` and `remux` accept these options. `--lang`, `--name`, `--default` and `--forced` take `ID=VALUE` and can be repeated. The others each appear once; the four `--drop-...` options are called "drop options" below.

| Option | Effect | Example |
|---|---|---|
| `--lang ID=LANG` | Set the language. Accepts ISO 639-2 codes (`eng`) or BCP 47 tags (`en-US`). | `--lang 1=eng` |
| `--name ID=NAME` | Set the track name. An empty value removes it. | `--name 2="Director's commentary"` |
| `--default ID=0\|1` | Set or clear the "default track" flag. Also accepts `true` and `false`. | `--default 1=1 --default 2=0` |
| `--forced ID=0\|1` | Set or clear the "forced display" flag. | `--forced 3=1` |
| `--title TITLE` | Set the file (segment) title. `--title ""` removes it. | `--title "Movie (2024)"` |
| `--drop-att all\|IDS` | Remove all attachments, or a comma-separated list. | `--drop-att all`, `--drop-att 1,3` |
| `--drop-chapters` | Remove all chapters. | |
| `--drop-global-tags` | Remove the global (file-level) tags. | |
| `--drop-track-tags` | Remove the tags of every track. | |

### `mkvtn` / `mkvtn tui [FILE]`

Opens the interactive TUI. If you give no file, it asks for a path. `mkvtn movie.mkv` is shorthand for `mkvtn tui movie.mkv`.

| Key | Action |
|---|---|
| `↑`/`↓` or `k`/`j` | Move between tracks and attachments |
| `space` | Keep or drop the item under the cursor: a track, chapters, global tags, track tags or an attachment |
| `a` | Toggle all attachments |
| `d` / `f` | Toggle the default / forced flag |
| `l` / `n` | Edit the language / name |
| `t` | Edit the title |
| `s` | Save in place with mkvpropedit. Needs a Matroska file and no dropped tracks; dropping attachments is fine. |
| `r` | Remux to a new file with mkvmerge. Asks for the output path, defaulting to `<name>.remux.mkv`. |
| `x` | Extract the track under the cursor next to the source file |
| `o` | Open another file |
| `esc` | Cancel a prompt or a running job |
| `q` / `ctrl+c` | Quit |

Edits stay in memory until you save (`s`) or remux (`r`).

### `mkvtn info [--json] FILE`

Prints the container format, the title, a track table (ID, type, codec, properties, language, default, forced, name; properties is the resolution for video, e.g. `1920x1080`, and the sample rate and channels for audio, e.g. `48kHz 6ch`) a line for each of chapters, global tags and track tags that the file has (e.g. `Chapters (12 entries)`), and an attachment table (ID, MIME type, size, name). Works on any file mkvmerge can read, not just MKV.

- `--json` prints the raw `mkvmerge -J` output instead, for use in scripts.

```sh
mkvtn info movie.mkv
mkvtn info --json movie.mkv | jq '.tracks[] | select(.type=="audio") | .id'
```

### `mkvtn edit FILE [options]`

Changes the file's header in place with `mkvpropedit`. It finishes almost instantly because it doesn't rewrite the file.

- Matroska files only; use `remux` for anything else.
- Can't remove tracks; use `remux` for that.
- Can remove attachments, chapters and tags with the drop options.

```sh
mkvtn edit movie.mkv --lang 1=eng --name 1=Stereo --default 2=0 --forced 3=1
mkvtn edit movie.mkv --title "Movie (2024)"
mkvtn edit movie.mkv --drop-att all
```

### `mkvtn remux FILE -o OUT [options]`

Writes a new file with `mkvmerge`, with a progress display. The input can be any format mkvmerge reads, such as MP4, AVI or TS.

| Option | Effect |
|---|---|
| `-o OUT` | Output file. Required. Can't be the input file. |
| `--drop IDS` | Comma-separated track IDs to leave out |
| drop options | `--drop-att`, `--drop-chapters`, `--drop-global-tags`, `--drop-track-tags`, as above |
| `-f` | Overwrite `OUT` if it already exists |
| track options | As in the table above, applied to the kept tracks |

```sh
mkvtn remux movie.mkv -o clean.mkv --drop 2,4 --drop-att all
mkvtn remux movie.mp4 -o movie.mkv --lang 1=jpn --title "Movie"
```

### `mkvtn extract FILE ID... [-d DIR] [-f]`

Extracts one or more tracks with `mkvextract`. It names each file `<stem>.track<ID>.<lang>.<ext>`, picks the extension from the codec (`.srt`, `.ass`, `.sup`, `.aac`, `.ac3`, `.flac`, `.h264`, `.h265`, and so on, with `.bin` as the fallback), and prints the paths it wrote.

| Option | Effect |
|---|---|
| `-d DIR` | Output directory. Defaults to the source file's directory. |
| `-f` | Overwrite existing output files |

```sh
mkvtn extract movie.mkv 3 4 -d subs/    # -> subs/movie.track3.eng.srt, subs/movie.track4.ger.ass
```

### `mkvtn version`

Prints mkvtn's own version (the git tag it was built from), then the detected `mkvmerge --version` line. Exits with `1` if MKVToolNix is missing or older than v88.

### `mkvtn help`

Prints the usage summary. `-h` and `--help` do the same, on any command.

## Examples

Strip attachments from every MKV in a folder, in place.

Linux:

```sh
for f in *.mkv; do mkvtn edit "$f" --drop-att all; done
```

PowerShell:

```powershell
Get-ChildItem *.mkv | ForEach-Object { mkvtn edit $_.FullName --drop-att all }
```

Use a portable MKVToolNix for a single command:

```powershell
$env:MKVTOOLNIX_DIR = "C:\Tools\mkvtoolnix"; mkvtn info movie.mkv
```
