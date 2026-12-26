# gomi demo for the README (light theme variant of demo-readme.tape)
#
# The same steps as demo-readme.tape; keep them in sync. gomi takes its
# tokyonight-day theme here, which is made for this background.
#
# Run with: mise run demo demo-readme-light
# Requirements: Docker

Output demo-readme-light.mp4

Set Theme { "name": "gomi-light", "black": "#0f0f14", "red": "#f52a65", "green": "#587539", "yellow": "#8c6c3e", "blue": "#2e7de9", "magenta": "#9854f1", "cyan": "#007197", "white": "#6172b0", "brightBlack": "#a1a6c5", "brightRed": "#f52a65", "brightGreen": "#587539", "brightYellow": "#8c6c3e", "brightBlue": "#2e7de9", "brightMagenta": "#9854f1", "brightCyan": "#007197", "brightWhite": "#3760bf", "background": "#e1e2e7", "foreground": "#3760bf", "selection": "#b6bfe2", "cursor": "#3760bf" }

Set Shell "bash"
Set FontSize 20
Set Width 1400
Set Height 900
Set Padding 20
Set WindowBar ""
Set TypingSpeed 50ms

# --- Hidden setup ---
Hide
Type "source /data/setup.sh"
Enter
Sleep 2s
Type "sed -i 's/theme: gomi/theme: tokyonight-day/' ~/.config/gomi/config.yaml"
Enter
Type "clear"
Enter
Sleep 500ms
Show

# --- Demo starts ---
Sleep 700ms
Type "ls" Sleep 350ms Enter Sleep 1s
Type "gomi debug.log scratch.txt" Sleep 350ms Enter Sleep 1s
Type "ls" Sleep 350ms Enter Sleep 1.5s

# Open the trash: it starts with what was deleted here
Type "gomi -b" Sleep 350ms Enter Sleep 2s
Down@400ms 4
Sleep 1s

# Every file, by the places they were deleted from, then by command
Type "." Sleep 2s
Type "v" Sleep 2s
Down@400ms 2
Type "l" Sleep 2s

# The picker: type part of a name
Type "v" Sleep 1s
Type@150ms "dbg" Sleep 1.5s
Escape Sleep 300ms
Space Sleep 500ms
Type "/" Sleep 300ms
Backspace@150ms 3
Type@150ms "scr" Sleep 1s
Escape Sleep 300ms
Space Sleep 500ms
Enter Sleep 1s
Type "y" Sleep 2s

Type "ls" Sleep 350ms Enter Sleep 2.5s
