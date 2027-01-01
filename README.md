# 🗑️ A Safer Alternative to the UNIX `rm` Command!

<a href="https://gomi.dev"><img align="left" width="96px" src="./docs/favicon/web-app-manifest-512x512.png" alt="image"/></a>

`gomi` (meaning "trash" in Japanese) is a simple CLI tool written in Go that adds trash can functionality to the command line.

In a typical CLI, there’s no "trash" folder like in graphical file managers. This means if you accidentally delete important files using the `rm` command, restoring them can be very difficult. That's where `gomi` comes in. Unlike `rm`, which permanently deletes files, `gomi` moves them to the trash, allowing you to easily restore files whenever necessary. If you’re used to `rm` in the shell, `gomi` works as a more convenient, safer alternative.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="./docs/demo/readme-light.gif" />
  <img src="./docs/demo/readme.gif" alt="gomi demo: delete files, browse the trash and restore them" />
</picture>

[![Release](https://github.com/babarot/gomi/actions/workflows/release.yaml/badge.svg)](https://github.com/babarot/gomi/actions/workflows/release.yaml)
[![Tests](https://github.com/babarot/gomi/actions/workflows/build.yaml/badge.svg)](https://github.com/babarot/gomi/actions/workflows/build.yaml)
[![Coverage](https://img.shields.io/endpoint?url=https://gist.githubusercontent.com/babarot/09e491ead047d9430c6b40cc7d4107c8/raw/gomi-coverage.json)](https://github.com/babarot/gomi/actions/workflows/build.yaml)

## Features

- 🔄 Familiar syntax - works just like rm command but with a safety net
- 🎯 [XDG Trash spec](https://specifications.freedesktop.org/trash/latest/) compliant - integrates perfectly with your desktop environment
- 👀 Beautiful TUI for browsing and restoring deleted files
- ⚡️ Blazing fast with concurrent operations
- 🖥️ Cross-platform support (Linux, macOS, Windows)
- 🎨 Syntax highlighting for previewing trashed files
- 🔍 Powerful search and filtering capabilities
- 💽 Multi-Volume Support - Handle file deletions across multiple mount points effortlessly
- ⚙️  Rich Configuration - Customize everything from file filters to preview options, views and themes

<!--
- Functions like the `rm` command but moves files to the trash instead of permanently deleting them.
- Follows the [XDG Trash specification](https://specifications.freedesktop.org/trash/latest/) for modern Linux desktop environments:
  - Supports `$XDG_DATA_HOME/Trash` or `~/.local/share/Trash`
  - Compatible with other applications using the XDG trash
- Simple and intuitive restoration process with a user-friendly interface.
- Compatible with most of the flags available for the `rm` command.
- Allows easy searching of deleted files using fuzzy search.
- Customizable via a YAML configuration file:
  - Filter what files to show (using regexp patterns, file globs, file size, etc.).
  - Customize file content colorization.
  - Define the command to list directory contents.
  - Customize visual styles (e.g., color of selected files).
-->

For detailed information about gomi's architecture and design decisions, see [architecture.md](./docs/architecture.md).

## Usage

`gomi` is compatible with `rm` flags (like `-i`, `-f`, and `-r`), so you can easily replace `rm` by setting up an alias:

```bash
alias rm=gomi
```

I developed `gomi` as a safer replacement for `rm`, so setting up the alias is recommended. However, feel free to adjust to your preferences. The instructions below assume the alias is set.

Move files to the trash:

```bash
rm files
```

Restore a file to its original location. The `--restore` flag is a bit long, so you can use the shorthand `-b`:

```bash
rm -b
```

This opens the trash under the prompt, using the rows below it (see `ui.height`):

```
 gomi  12 in the trash · 1.7K                  in ~/projects/gomi · view: group
── Today ─────────────────────────────────────────────────────── 1 file · 72B ──
▎   10:00   main.go                    ~/projects/gomi                    72B
── Thursday ─────────────────────────────────────────────────── 2 files · 78B ──
    10:00 ┌ README.md                  ~/projects/gomi                    44B
          └ config.yaml                ~/projects/gomi                    34B !
```

- `enter` restores the file under the cursor, or the selected files. `space` selects the file under the cursor, or every file of a batch; `a` selects every file under the heading (or in the batch) the cursor is in, and `ctrl+a` every file shown. Pressing them again drops those files.
- When the terminal is wide enough, the list shows a preview of the file under the cursor on its right (see `ui.preview.position`).
- `/` narrows the list by name or by the directory a file was deleted from. `esc` clears what was typed, then the selection. A term looks at one thing only:
  - `name:iso`: part of the file's name
  - `from:~/src`: part of the directory it was deleted from
  - `size:>10GB`: its size, with `>`, `>=`, `<` or `<=` and B, KB, MB, GB or TB (of 1024); a directory still being sized stays until its size is known
  - `deleted:<7d`: how long ago it was deleted, in m, h, d, w, mo or y

  Two `size:` or `deleted:` terms make a range (`size:>1GB size:<10GB`). While typing, `tab` completes a key and goes round the values of `name:` and `from:` that the rest of the filter leaves, and the faint text after the cursor says what comes next.
- The list shows as soon as part of the trash is read; a trash on another volume, such as one on a network share, is added once it is read, and the count line says that the rest is still read.
- `.` switches between the files deleted in the current directory and every file. The list starts with the files deleted here when there are any (see `ui.scope`); while the rest of the trash is read, it follows the files read later until a key is pressed.
- `v` goes to the next view:
  - `group`: the files under headings that follow the order `s` chooses: the day they were deleted (the files deleted by one command drawn together), the first letter of the name, the unit of the size, or the directory they were deleted from
  - `batches`: the files by the command that deleted them; `l` and `h` open and close a batch
  - `picker`: one row a file, typing to find it as in fzf; `esc` hands the keys to the list, where `space` selects
- `s` chooses the order on the status line: newest or oldest first, by name, largest first, or by where a file was deleted from. `group` puts the files under headings that follow it, the headings in the same order; `batches` orders the batches and the files in them; the picker orders the files while the filter has no words. The header says the order when it is not newest first.
- `?` shows every key.
- A click puts the cursor on a file, a click on `view:` in the header goes to the next view as `v` does, and the wheel moves the cursor in the list and scrolls the preview under the pointer. This works while typing in the filter too, keeping what was typed. Dragging the edge of the preview beside the list resizes it, and a double click on the edge puts it back; the size is kept for the next launch in `$XDG_STATE_HOME/gomi/state.json` (`~/.local/state/gomi/state.json`). Restoring and deleting stay on keys. While gomi takes the mouse, hold Shift (Option in some terminals) to select text on the screen.

A mark at the end of a row tells what restoring the file would meet: `!` means something has its name there now, and `+` means its directory is gone, so gomi makes it again.

When something is in the way of a file `enter` restores, a pane opens under the list with a row for each file and how it goes back. A file whose name is taken gets a new name (`notes_1.txt`); `r` edits it, `o` puts what is there in the trash and restores over it, and `s` leaves the file in the trash. Two files from the same path take the same place too: the newest goes back under its name, and the others are asked about. `enter` restores, and `esc` goes back to the list with the files still selected. When nothing is in the way, the status line asks (see `restore.confirm`). A file that cannot be restored keeps gomi open, with the pane telling why, so that it can be tried again, renamed or skipped. Once gomi is gone, it prints what it replaced, and what it could not restore on stderr, exiting with 1.

## Installation

### Getting Started in Seconds

Get started with `gomi` in just one command:

```bash
curl -fsSL https://gomi.dev/install | bash
```

To install it in a specific directory (e.g., `~/.local/bin`):

```bash
curl -fsSL https://gomi.dev/install | PREFIX=~/.local/bin bash
```

| Environment Variable | Description | Default |
|---|---|---|
| `VERSION` | Version to install (available versions are listed on [Releases](https://github.com/babarot/gomi/releases)) | `latest` |
| `PREFIX`  | Installation path | `~/bin` |


### From Prebuilt Binaries

Download the latest precompiled binary from [GitHub Releases][release] and place it in a directory included in your `$PATH`.

### Using a CLI package manager

[![Packaging status](https://repology.org/badge/vertical-allrepos/gomi.svg?columns=2)](https://repology.org/project/gomi/versions)

#### Using [afx](https://github.com/babarot/afx)

Write a YAML manifest, then run the `install` command.

```yaml
github:
- name: babarot/gomi
  description: Trash can in CLI
  owner: babarot
  repo: gomi
  release:
    name: gomi
    tag: v1.14.3
  command:
    link:
    - from: gomi
    alias:
      rm: gomi
```

```bash
afx install
```

#### Using [Homebrew](https://brew.sh/)

```bash
brew install gomi
```

#### Using [Scoop](https://scoop.sh/)

```bash
scoop bucket add babarot https://github.com/babarot/scoop-bucket
scoop install gomi
```

#### Using [AUR](https://aur.archlinux.org/gomi.git)

You can install `gomi` using an AUR helper:

```bash
yay -S gomi
```

```bash
paru -S gomi
```

Find it [on AUR](https://aur.archlinux.org/packages/gomi/).

## Verifying a release

Each archive of a release, and its checksums file, comes with a [build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) made by the release workflow. Check that an archive you downloaded was built by that workflow from this repository with the [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify):

```bash
gh attestation verify gomi_Darwin_arm64.tar.gz \
  --repo babarot/gomi \
  --signer-workflow babarot/gomi/.github/workflows/release.yaml \
  --source-ref refs/heads/main
```

A checksum taken from the same release only shows that the download matches that release; the attestation also shows that the archive was built by this repository's release workflow, not uploaded from somewhere else. Releases before the first one with attestations have none.

## Configuration

<!--
In `gomi`, you can customize its behavior and appearance using a YAML configuration file. When you run `gomi` for the first time, a default config (like the one below) will be automatically generated at `~/.config/gomi/config.yaml`.
-->

You can customize `gomi`'s behavior and appearance with a YAML configuration file. The first time you run `gomi`, a default config will be automatically generated at `~/.config/gomi/config.yaml`. A key left out of the file keeps its default, so the file only needs the keys you change.

Here is an example of the default config:

```yaml
# Controls the core functionality of gomi's trash operations.
# Includes settings for trash directory strategy (XDG or legacy),
# restoration behavior, and permanent deletion features.
# These settings directly affect how files are handled.
core:
  trash:
    strategy: auto      # or "xdg" or "legacy"
                        # Strategy determines which trash specification to use.

    gomi_dir: ~/.gomi   # Path to store trashed files. Can be changed to another location.
                        # Supports environment variable expansion like $HOME or ~.
                        # If empty, defaults to ~/.gomi.
                        # Used with strategy "legacy". With "auto", gomi uses the XDG trash
                        # and also reads ~/.gomi if it exists.

    home_fallback: true # If true, fallbacks to home trash when external trash fails

    forbidden_paths:    # List of paths that cannot be moved to trash for safety.
                        # Each path protects itself and everything inside it ("/" protects only itself).
                        # To protect a directory itself while allowing its contents to be trashed,
                        # write it as { path: "$HOME/.config", recursive: false }.
                        # Symlinks are resolved, so "/var" also covers "/private/var" on macOS.
                        # Files inside $TMPDIR stay removable even when a listed path contains it
                        # (e.g. "/var" and macOS's /var/folders/.../T); $TMPDIR itself does not,
                        # even when the path containing it is not recursive.
                        # "/etc" and "/var" protect only themselves by default, so the files in them
                        # can be trashed and restored instead of being removed with rm.
      - "$HOME/.local/share/Trash"
      - "$HOME/.trash"
      - "$XDG_DATA_HOME/Trash"
      - "/tmp/Trash"
      - "/var/tmp/Trash"
      - "$HOME/.gomi"
      - "/"
      - { path: "/etc", recursive: false }
      - "/usr"
      - { path: "/var", recursive: false }
      - "/bin"
      - "/sbin"
      - "/lib"
      - "/lib64"

  restore:
    confirm: true       # If true, the status line asks before restoring files nothing is in the way of
                        # ('y' restores, 'esc' goes back); a file in the way always opens the restore pane
    verbose: true       # If true, prints each file restored and skipped once gomi is gone

  permanent_delete:
    enable: false       # If true, enables permanent deletion of files from trash.
                        # When enabled, files can be deleted permanently using the 'D' key:
                        # the status line asks, and 'y' deletes them, 'n' or 'esc' keeps them.
                        # This operation is irreversible and bypasses the trash.
                        # Default is false for safety.

# Customizes the interactive interface used during file restoration.
# Provides detailed customization of colors, layouts, and preview features.
# Controls how files and directories are displayed in both list and detail views.
ui:
  height: auto # rows below the prompt, at least half the terminal; or a number ("30") or a share ("40%")
  view: group # the view the list starts in: group, batches or picker
  views: [group, batches, picker] # the views v goes through
  # recent and places, the views before group, are still read: both as group,
  # places by where the files were deleted from
  scope: auto # what the list starts with: here (files deleted in this directory), all, or auto (here when there are any)
  theme: gomi # or catppuccin-mocha, catppuccin-latte, nord, tokyonight-night, tokyonight-storm, tokyonight-moon, tokyonight-day
  # ui.style and ui.preview.colorscheme, which older configs have, still set
  # colors of the gomi theme; other themes ignore them
  density: spacious # not used; each file takes one row
  preview:
    syntax_highlight: true
    directory_command: ls -GF -1 -A --color=always # run in the directory; give eza and others that read paths from stdin a "." (eza -T .)
    position: auto # where the list shows the preview: auto (right when wide enough), right, below or none
    image: auto # how images are drawn: auto (kitty graphics protocol when the terminal answers for it, else half blocks), kitty or halfblocks
  exit_message: ""     # Printed when the TUI exits, e.g. "bye!"
  paginator_type: dots # not used; the list scrolls instead of paging

# Configures which files appear in the restoration list.
# Note: While all trash operations are recorded in history,
# these settings only control file visibility when browsing the trash (`gomi -b`).
# Provides filtering options by age, patterns, size, etc.,
# to help manage large trash directories.
history:
  include:
    within_days: 365 # Only show files deleted in the last 365 days
  exclude:
    files:
    - .DS_Store      # Exclude .DS_Store files
    patterns:
    - "^go\\..*"     # Exclude files starting with "go."
    globs:
    - "*.jpg"        # Exclude JPEG files
    size:
      min: ""        # No minimum size filter (set e.g. "1KB" to exclude empty files)
      max: 10GB      # Exclude files larger than 10GB

# Enables debugging and operation logging for gomi.
# When enabled, records all operations including file movements,
# restorations, and encountered errors.
# Includes rotation settings to manage log file sizes and retention.
logging:
  enabled: true      # Enable/disable logging
  level: debug       # Available levels: debug, info, warn, error
  rotation:
    max_size: 10MB   # Maximum size of each log file
    max_files: 3     # Number of old log files to retain
```

## Pruning Trash Files

The `--prune` option allows you to manage your trash contents by permanently removing files based on various criteria.

### Basic Usage

```bash
gomi --prune=<argument>
```

### Use Cases

#### 1. Remove Orphaned Metadata Files

Orphaned metadata refers to `.trashinfo` files that have lost their corresponding data files in the trash. In the XDG trash specification, each trashed file has two components:
- The actual file data (stored in `files/`)
- A metadata file (stored in `info/` with `.trashinfo` extension) containing information about when and where the file was deleted from

When the data file is lost but the metadata file remains, it becomes "orphaned". This can happen due to:
- Manual deletion of files from the trash
- System crashes during trash operations
- Disk errors or file system corruption

To clean up these orphaned metadata files:
```bash
gomi --prune=orphans
```

This command identifies and removes orphaned `.trashinfo` files to maintain trash consistency.

#### 2. Remove Files Older Than Specified Duration
Remove files that were moved to trash before the specified duration:

```bash
gomi --prune=1y     # Remove files older than 1 year
gomi --prune=6m     # Remove files older than 6 months
gomi --prune=30d    # Remove files older than 30 days
gomi --prune=1w     # Remove files older than 1 week
```

#### 3. Remove Files Within a Time Range
Remove files that were moved to trash within a specific time range:

```bash
gomi --prune=2m,3m  # Remove files trashed between 2 and 3 months ago
gomi --prune=0d,1d  # Remove files trashed today (0-1 day ago)
gomi --prune=1w,2w  # Remove files trashed between 1 and 2 weeks ago
```

#### 4. Preview What Would Be Removed

Add `--dry-run` to see which files would be removed without removing anything. It works with all the arguments above, and no confirmation is asked:

```bash
gomi --prune=30d --dry-run           # A table on a terminal, one path per line when piped
gomi --prune=30d --dry-run=table     # Always a table
gomi --prune=30d --dry-run=text      # Always one path per line (the path in the trash)
gomi --prune=30d --dry-run=json      # Always JSON, with the original and trash paths
gomi --prune=orphans --dry-run=text  # Paths of orphaned .trashinfo files
```

For example, to see how much space each file takes:

```bash
gomi --prune=30d --dry-run=text | while IFS= read -r f; do du -sh "$f"; done
```

The format must be given with `=`. `--dry-run json` is read as `--dry-run` followed by an argument `json`.

### Duration Format

The following duration units are supported:
- `h`, `hour`, `hours` (hours)
- `d`, `day`, `days` (days)
- `w`, `week`, `weeks` (weeks)
- `m`, `month`, `months` (months)
- `y`, `year`, `years` (years)

### Additional Notes

- Arguments can be specified with either commas or separate `--prune` flags:
  ```bash
  gomi --prune=1d,7d          # Using comma
  gomi --prune=1d --prune=7d  # Using multiple flags (same result)
  ```


- When more than two durations are specified, gomi uses the shortest and longest durations as the range:
  ```bash
  gomi --prune=0d,1d,3d   # Treats as 0d,3d (today to 3 days ago)
  gomi --prune=2w,3d,1m   # Treats as 3d,1m (3 days to 1 month ago)
  ```

    The order of arguments doesn't matter - gomi will always use the most recent (shortest duration) and oldest (longest duration) as the time range boundaries.

- The `orphans` argument cannot be combined with duration arguments.
- This operation permanently deletes files and cannot be undone. Double confirmation will be required before deletion.
- `--dry-run` takes precedence over `-f`, so `gomi --prune=30d -f --dry-run` removes nothing.

## Debugging

Gain deeper insights into `gomi`'s operations by using the `--debug` flag:

```bash
# Show existing log file content
gomi --debug

# Follow new log entries in real-time (requires logging enabled)
gomi --debug=live
```

The `--debug` flag has two modes:

- Full-view mode (without `=live`, or with `=full`)
  - Shows the entire content of the existing log file.
- Live-view mode (with `=live`)
  - Follows and displays new log entries in real-time, similar to `tail -f`.
  - While running `gomi --debug=live`, you can open another terminal and execute `gomi` commands to monitor live log updates.
  - This feature is invaluable for troubleshooting and tracking `gomi`'s actions in real-time.

> [!NOTE]
> To use any debug features, logging must be enabled in the configuration file. The `--debug` flag only displays logs; it does not enable logging by itself.
> 
> ```yaml
> logging:
>   enabled: true # Enable logging functionality
> ```

## Related

### CLI Trash Tools

- [andreafrancia/trash-cli](https://github.com/andreafrancia/trash-cli)
- [sindresorhus/trash](https://github.com/sindresorhus/trash)

### Editor Integration

- [babarot/rm.nvim](https://github.com/babarot/rm.nvim) - Neovim plugin for safe file deletion with `gomi` support

## License

[MIT][license]

[release]: https://github.com/babarot/gomi/releases/latest
[license]: https://b4b4r07.mit-license.org
