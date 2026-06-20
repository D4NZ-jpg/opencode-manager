# Generate a polished terminal demo for the README.
#
# Run from the repository root:
#
#     vhs vhs/opencode-manager.tape

Output assets/opencode-manager.gif

Require go
Require sqlite3

Set Width 1500
Set Height 900
Set FontSize 18
Set FontFamily "Menlo"
Set Padding 18
Set WindowBar Colorful
Set WindowBarSize 36
Set TypingSpeed 28ms

Hide
Type "rm -rf /tmp/ocm-demo && mkdir -p /tmp/ocm-demo && sqlite3 /tmp/ocm-demo/demo.db < demo/opencode-demo.sql && go build -o /tmp/ocm-demo/opencode-manager . && cd /tmp/ocm-demo && alias ocm=./opencode-manager && clear"
Enter
Sleep 5s
Ctrl+L
Show

Type "ocm --db demo.db"
Sleep 300ms
Enter
Sleep 1800ms

Tab
Sleep 1300ms

Tab
Sleep 1200ms

Tab
Sleep 1200ms

Type "f"
Sleep 900ms

Tab
Sleep 900ms
Tab
Sleep 900ms
Tab
Sleep 900ms
Tab
Sleep 1200ms

Type "?"
Sleep 1300ms
Type "?"
Sleep 600ms

Ctrl+C

Hide
Type "cd - >/dev/null && rm -rf /tmp/ocm-demo"
Enter
