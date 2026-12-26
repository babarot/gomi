# Changelog

## [v1.14.3](https://github.com/babarot/gomi/compare/v1.14.2...v1.14.3) - 2026-12-26

### Bug fixes
- Make the gomi theme readable on a light background by @babarot in https://github.com/babarot/gomi/pull/247

## [v1.14.2](https://github.com/babarot/gomi/compare/v1.14.1...v1.14.2) - 2026-12-22

### Bug fixes
- Fix symlinks going to the wrong trash by @babarot in https://github.com/babarot/gomi/pull/246

## [v1.14.1](https://github.com/babarot/gomi/compare/v1.14.0...v1.14.1) - 2026-12-06
### Bug fixes
- Keep the TUI open when a permanent delete partly fails by @babarot in https://github.com/babarot/gomi/pull/225
### Improvements
- Ask about restoring in the TUI instead of after it by @babarot in https://github.com/babarot/gomi/pull/227
- Stop looking at every file again when opening the browser by @babarot in https://github.com/babarot/gomi/pull/228
- Show the list as soon as part of the trash is read by @babarot in https://github.com/babarot/gomi/pull/229

## [v1.14.0](https://github.com/babarot/gomi/compare/v1.13.0...v1.14.0) - 2026-12-03
### New Features
- Add Tokyo Night themes by @babarot in https://github.com/babarot/gomi/pull/218
### Bug fixes
- Keep the default of a key left out of the config file by @babarot in https://github.com/babarot/gomi/pull/223
### Deprecated features
- Choose the colors with ui.theme alone by @babarot in https://github.com/babarot/gomi/pull/220
### Improvements
- Bump chroma to v2 by @babarot in https://github.com/babarot/gomi/pull/217

## [v1.13.0](https://github.com/babarot/gomi/compare/v1.12.0...v1.13.0) - 2026-11-29
### New Features
- Narrow the list by size, age, name and where a file came from by @babarot in https://github.com/babarot/gomi/pull/212
- Group the list by the order, in place of recent and places by @babarot in https://github.com/babarot/gomi/pull/215
### Improvements
- Ask about a permanent delete on the status line by @babarot in https://github.com/babarot/gomi/pull/209
- Select with space and leave tab free by @babarot in https://github.com/babarot/gomi/pull/211
- Sort every view, choosing the order on the status line by @babarot in https://github.com/babarot/gomi/pull/213
- Link the blog post in English from the site by @babarot in https://github.com/babarot/gomi/pull/214
- Keep the list responsive with a large trash by @babarot in https://github.com/babarot/gomi/pull/216

## [v1.12.0](https://github.com/babarot/gomi/compare/v1.11.0...v1.12.0) - 2026-11-29
### New Features
- Support the mouse in the TUI by @babarot in https://github.com/babarot/gomi/pull/201
- Resize the preview by dragging its edge by @babarot in https://github.com/babarot/gomi/pull/203
### Bug fixes
- Fix the forbidden_paths recursive option added in #140 by @babarot in https://github.com/babarot/gomi/pull/204
- Create the trash on the file's mount when it has none by @babarot in https://github.com/babarot/gomi/pull/208
### Improvements
- Allow forbidden_paths to protect paths non-recursively by @AdamMagued in https://github.com/babarot/gomi/pull/140
- Let the files in /etc and /var be trashed by default by @babarot in https://github.com/babarot/gomi/pull/207

## [v1.11.0](https://github.com/babarot/gomi/compare/v1.10.1...v1.11.0) - 2026-11-17
### New Features
- Draw image previews with the kitty graphics protocol by @babarot in https://github.com/babarot/gomi/pull/191
### Bug fixes
- Draw half blocks again when their pane changes size by @babarot in https://github.com/babarot/gomi/pull/193
- Guard the lists of the test trash with a mutex by @babarot in https://github.com/babarot/gomi/pull/197
### Improvements
- Draw half blocks without pixterm by @babarot in https://github.com/babarot/gomi/pull/194
- Measure directory sizes for the size filter in parallel by @babarot in https://github.com/babarot/gomi/pull/198

## [v1.10.1](https://github.com/babarot/gomi/compare/v1.10.0...v1.10.1) - 2026-10-26
### Bug fixes
- Use $topdir/.Trash/$uid only under a valid .Trash by @babarot in https://github.com/babarot/gomi/pull/184
- Resolve .. in a path to put the way rm does by @babarot in https://github.com/babarot/gomi/pull/186
- Keep strategy auto on the XDG trash when gomi_dir is set by @babarot in https://github.com/babarot/gomi/pull/190
### Improvements
- Read .trashinfo files in parallel when listing the XDG trash by @babarot in https://github.com/babarot/gomi/pull/182
- Show the UI while the trash is read by @babarot in https://github.com/babarot/gomi/pull/183
- List a directory with the builtin listing when the command lists nothing by @babarot in https://github.com/babarot/gomi/pull/189

## [v1.10.0](https://github.com/babarot/gomi/compare/v1.9.1...v1.10.0) - 2026-10-26
### Bug fixes
- Keep the copy when Move cannot remove all of the source by @babarot in https://github.com/babarot/gomi/pull/177
- List and keep dangling symlinks in the XDG trash by @babarot in https://github.com/babarot/gomi/pull/179
### Refactorings
- Measure coverage over the TUI and CLI and test where data can be lost by @babarot in https://github.com/babarot/gomi/pull/175

## [v1.9.1](https://github.com/babarot/gomi/compare/v1.9.0...v1.9.1) - 2026-10-25
### Bug fixes
- Ask for a new name when a broken symlink has the restored file's name by @babarot in https://github.com/babarot/gomi/pull/166
- Draw the whole placeholder of a name with combining characters by @babarot in https://github.com/babarot/gomi/pull/167
- Judge XDG directories by their disk usage in the size filter by @babarot in https://github.com/babarot/gomi/pull/169
- Give the site's scripts a URL of each deploy's own by @babarot in https://github.com/babarot/gomi/pull/174
### Improvements
- Redesign gomi.dev around the trash can and a working rm -b by @babarot in https://github.com/babarot/gomi/pull/170
### Refactorings
- Split the site's terminal into modules and check it against the goldens by @babarot in https://github.com/babarot/gomi/pull/171
- Write each color of the site once, with light-dark() by @babarot in https://github.com/babarot/gomi/pull/172

## [v1.9.0](https://github.com/babarot/gomi/compare/v1.8.0...v1.9.0) - 2026-10-25
### New Features
- List the trash by the day files were deleted on by @babarot in https://github.com/babarot/gomi/pull/154
- Open the preview over the whole UI with space by @babarot in https://github.com/babarot/gomi/pull/156
- Show the preview beside the list by @babarot in https://github.com/babarot/gomi/pull/157
- Switch the list between recent, places and batches with v by @babarot in https://github.com/babarot/gomi/pull/158
- Mark what restoring each file would meet by @babarot in https://github.com/babarot/gomi/pull/159
- Add the picker view by @babarot in https://github.com/babarot/gomi/pull/160
- Show the files deleted here first and the keys over the view by @babarot in https://github.com/babarot/gomi/pull/161
### Bug fixes
- Clear the browser off the screen when it closes by @babarot in https://github.com/babarot/gomi/pull/164
### Improvements
- Describe the new browser in the README by @babarot in https://github.com/babarot/gomi/pull/162
- Generate the favicons from a pixel map of the icon by @babarot in https://github.com/babarot/gomi/pull/163
- Record the demo GIFs in Docker with mise run demo by @babarot in https://github.com/babarot/gomi/pull/165

## [v1.8.0](https://github.com/babarot/gomi/compare/v1.7.0...v1.8.0) - 2026-10-25
### New Features
- Choose the TUI's colors with ui.theme by @babarot in https://github.com/babarot/gomi/pull/153
### Improvements
- Filter the trash by period first and by size last by @babarot in https://github.com/babarot/gomi/pull/149
- Record which run trashed each file by @babarot in https://github.com/babarot/gomi/pull/151
- Read the detail view in the background by @babarot in https://github.com/babarot/gomi/pull/152

## [v1.7.0](https://github.com/babarot/gomi/compare/v1.6.5...v1.7.0) - 2026-10-24
### New Features
- Add --dry-run to show what --prune would remove by @babarot in https://github.com/babarot/gomi/pull/138
### Bug fixes
- Fix files with the same name failing to be trashed at once by @babarot in https://github.com/babarot/gomi/pull/136
- Fix the delete confirmation deleting the wrong files by @babarot in https://github.com/babarot/gomi/pull/145
### Refactorings
- Add golden tests for the TUI views by @babarot in https://github.com/babarot/gomi/pull/144
- Clean up unused code and the state of the TUI by @babarot in https://github.com/babarot/gomi/pull/146
- Upgrade Bubble Tea, Bubbles, Lip Gloss and log to v2 by @babarot in https://github.com/babarot/gomi/pull/147
- Draw the TUI with a palette of named colors by @babarot in https://github.com/babarot/gomi/pull/148
### Others
- Sync shared files from github-config by @babarot in https://github.com/babarot/gomi/pull/141

## [v1.6.5](https://github.com/babarot/gomi/compare/v1.6.4...v1.6.5) - 2026-09-30
### Bug fixes
- Fix forbidden path checks on macOS and allow removing files in $TMPDIR by @babarot in https://github.com/babarot/gomi/pull/135
### Improvements
- Show reason and sudo hint when prune fails to remove files by @babarot in https://github.com/babarot/gomi/pull/133

## [v1.6.4](https://github.com/babarot/gomi/compare/v1.6.3...v1.6.4) - 2026-06-07
### Improvements
- fix: keep restore TUI within terminal bounds (closes #125) by @babarot in https://github.com/babarot/gomi/pull/127
- Allow --prune to skip confirmation with -f by @babarot in https://github.com/babarot/gomi/pull/129
### Refactorings
- Fix concurrency safety: eliminate global SelectionManager and add mutex to legacy Storage by @babarot in https://github.com/babarot/gomi/pull/118
- Refactor: extract Trash interface, move orphan logic, and DRY up XDG storage by @babarot in https://github.com/babarot/gomi/pull/119
- Refactor: decouple config, remove unused fields, and narrow UI dependencies by @babarot in https://github.com/babarot/gomi/pull/120
- Update architecture docs and rename manager variables to match Trash interface by @babarot in https://github.com/babarot/gomi/pull/121
- Fix fundamental design issues: circular references, untestable prompts, and implicit init() by @babarot in https://github.com/babarot/gomi/pull/122
- Reduce syscalls in gomi -b restore path by @babarot in https://github.com/babarot/gomi/pull/123

## [v1.6.3](https://github.com/babarot/gomi/compare/v1.6.2...v1.6.3) - 2026-03-20
### Bug fixes
- Fix files with dollar signs in names being incorrectly expanded by @babarot in https://github.com/babarot/gomi/pull/111
- Fix cross-device link error in legacy storage by @babarot in https://github.com/babarot/gomi/pull/112
### Improvements
- Fix empty files being excluded from restore list by @babarot in https://github.com/babarot/gomi/pull/110
- Fix gomi_dir being ignored when strategy is auto by @babarot in https://github.com/babarot/gomi/pull/113
- Fix colors invisible on light terminal backgrounds by @babarot in https://github.com/babarot/gomi/pull/114

## [v1.6.2](https://github.com/babarot/gomi/compare/v1.6.1...v1.6.2) - 2026-02-12
### Bug fixes
- Fix: Use os.Lstat instead of os.Stat to support broken symlinks by @babarot in https://github.com/babarot/gomi/pull/106
### Others
- Fix dead link by @daaa1k in https://github.com/babarot/gomi/pull/108

## [v1.6.1](https://github.com/babarot/gomi/compare/v1.6.0...v1.6.1) - 2025-06-19
### New Features
- Make forbidden paths configurable by @babarot in https://github.com/babarot/gomi/pull/95
- Customise styles on the filter matching/prompt by @babarot in https://github.com/babarot/gomi/pull/101

## [v1.6.0](https://github.com/babarot/gomi/compare/v1.5.1...v1.6.0) - 2025-02-26
### New Features
- Add `--prune` option for trash management by @babarot in https://github.com/babarot/gomi/pull/88
- Implement UI-based Strict Confirmation (Following Terminal Prompt) by @babarot in https://github.com/babarot/gomi/pull/89
- Add Image Preview in Detail View by @babarot in https://github.com/babarot/gomi/pull/92
### Refactorings
- Add tests  by @babarot in https://github.com/babarot/gomi/pull/86
- Add immediate renderer instead of using immediately flag by @babarot in https://github.com/babarot/gomi/pull/87
### Website Updates
- Add Website Carousel and Reorganize Project Documentation by @babarot in https://github.com/babarot/gomi/pull/90
- Tweak site designs, animations and layouts by @babarot in https://github.com/babarot/gomi/pull/91
### Others
- Add strict YES validation to confirm prompt by @babarot in https://github.com/babarot/gomi/pull/85

## [v1.5.1](https://github.com/babarot/gomi/compare/v1.5.0...v1.5.1) - 2025-02-23
### New Features
- Add Log Rotation feature by @babarot in https://github.com/babarot/gomi/pull/82

## [v1.5.0](https://github.com/babarot/gomi/compare/v1.4.3...v1.5.0) - 2025-02-21
### New Features
- Add Permanent Deletion Feature with Confirmation Dialog   by @babarot in https://github.com/babarot/gomi/pull/79
### Refactorings
- Large-scale Code Refactoring for Better Architecture by @babarot in https://github.com/babarot/gomi/pull/81
### Others
- Create missing log path by @kariudo in https://github.com/babarot/gomi/pull/80

## [v1.4.3](https://github.com/babarot/gomi/compare/v1.4.2...v1.4.3) - 2025-02-17
### New Features
- Add toggle between trash and original path display in detail view by @babarot in https://github.com/babarot/gomi/pull/76
### Others
- Add windows wildcard support by @babarot in https://github.com/babarot/gomi/pull/75

## [v1.4.2](https://github.com/babarot/gomi/compare/v1.4.1...v1.4.2) - 2025-02-16

## [v1.4.1](https://github.com/babarot/gomi/compare/v1.4.0...v1.4.1) - 2025-02-16
### Refactorings
- Revise log system by @babarot in https://github.com/babarot/gomi/pull/70

## [v1.4.0](https://github.com/babarot/gomi/compare/v1.3.2...v1.4.0) - 2025-02-16
### New Features
- Support XDG Trash specification by @babarot in https://github.com/babarot/gomi/pull/69

## [v1.3.2](https://github.com/babarot/gomi/compare/v1.3.1...v1.3.2) - 2025-02-11

## [v1.3.1](https://github.com/babarot/gomi/compare/v1.3.0...v1.3.1) - 2025-02-11
### Others
- feat: added scoop config by @Souvlaki42 in https://github.com/babarot/gomi/pull/54

## [v1.3.0](https://github.com/babarot/gomi/compare/v1.2.2...v1.3.0) - 2025-02-10
### New Features
- Make moving files across different partitions possible by adding fallback to copy-and-delete by @babarot in https://github.com/babarot/gomi/pull/51
- Enhancements to Debugging and Installation Process by @babarot in https://github.com/babarot/gomi/pull/57
- Make trash dir configuable instead of being hardcoded to ~/.gomi by @babarot in https://github.com/babarot/gomi/pull/56
### Bug fixes
- Escape string to being passed to cd by @babarot in https://github.com/babarot/gomi/pull/60
### Others
- Refactor history package by @babarot in https://github.com/babarot/gomi/pull/49
- Fix typo, Causion -> Caution by @kianmeng in https://github.com/babarot/gomi/pull/52

## [v1.2.2](https://github.com/babarot/gomi/compare/v1.2.1...v1.2.2) - 2025-01-27

## [v1.2.1](https://github.com/babarot/gomi/compare/v1.2.0...v1.2.1) - 2025-01-27

## [v1.2.0](https://github.com/babarot/gomi/compare/v1.1.9...v1.2.0) - 2025-01-27
### New Features
- Add brand new UI for restore functionality (Bubble Tea integration) by @babarot in https://github.com/babarot/gomi/pull/44

## [v1.1.9](https://github.com/babarot/gomi/compare/v1.1.8...v1.1.9) - 2025-01-23
### New Features
- Support fuzzy search by @babarot in https://github.com/babarot/gomi/pull/42

## [v1.1.8](https://github.com/babarot/gomi/compare/v1.1.7...v1.1.8) - 2025-01-17
### Others
- Refactor by @babarot in https://github.com/babarot/gomi/pull/39

## [v1.1.7](https://github.com/babarot/gomi/compare/v1.1.5...v1.1.7) - 2023-03-21
- Bump by @babarot in https://github.com/babarot/gomi/pull/33

## [v1.1.6](https://github.com/babarot/gomi/compare/v1.1.5...v1.1.6) - 2023-03-21
- Bump by @babarot in https://github.com/babarot/gomi/pull/33

## [v1.1.5](https://github.com/babarot/gomi/compare/v1.1.4...v1.1.5) - 2023-03-20
- Fix release workflow by @babarot in https://github.com/babarot/gomi/pull/31

## [v1.1.4](https://github.com/babarot/gomi/compare/v1.1.3...v1.1.4) - 2023-03-20
- New version by @babarot in https://github.com/babarot/gomi/pull/30

## [v1.1.3](https://github.com/babarot/gomi/compare/v1.1.2...v1.1.3) - 2022-04-17
- Upgrade sys package for Darwin with go v1.18 by @nikukyugamer in https://github.com/babarot/gomi/pull/28

## [v1.1.2](https://github.com/babarot/gomi/compare/v1.1.1...v1.1.2) - 2022-02-17
- Fix typos in main.go by @kbrgl in https://github.com/babarot/gomi/pull/19
- Add todo by @babarot in https://github.com/babarot/gomi/pull/24
- Copied from #22 by @babarot in https://github.com/babarot/gomi/pull/25
- Update readme by @babarot in https://github.com/babarot/gomi/pull/26

## [v1.1.1](https://github.com/babarot/gomi/compare/v1.1.0...v1.1.1) - 2020-02-04
- Support homebrew formula in GoReleaser by @babarot in https://github.com/babarot/gomi/pull/17

## [v1.1.0](https://github.com/babarot/gomi/compare/v1.0.3...v1.1.0) - 2020-01-30

## [v1.0.3](https://github.com/babarot/gomi/compare/v1.0.2...v1.0.3) - 2020-01-20

## [v1.0.2](https://github.com/babarot/gomi/compare/v1.0.1...v1.0.2) - 2020-01-18

## [v1.0.1](https://github.com/babarot/gomi/compare/v1.0.0...v1.0.1) - 2020-01-18
- v1.0.0 by @babarot in https://github.com/babarot/gomi/pull/15

## [v1.0.0](https://github.com/babarot/gomi/compare/v0.1.7...v1.0.0) - 2020-01-18
- Parse flags without flag package by @babarot in https://github.com/babarot/gomi/pull/11

## [v0.1.7](https://github.com/babarot/gomi/compare/v0.1.6...v0.1.7) - 2016-10-21

## [v0.1.6](https://github.com/babarot/gomi/compare/v0.1.5...v0.1.6) - 2015-05-22

## [v0.1.5](https://github.com/babarot/gomi/compare/v0.1.4...v0.1.5) - 2015-05-12

## [v0.1.4](https://github.com/babarot/gomi/compare/v0.1.0...v0.1.4) - 2015-05-08

## [v0.1.2](https://github.com/babarot/gomi/commits/v0.1.2) - 2015-05-05

## [v0.1.0](https://github.com/babarot/gomi/commits/v0.1.0) - 2015-05-05
