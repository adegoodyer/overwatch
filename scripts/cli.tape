# Records docs/images/cli-light.gif and cli-dark.gif, the README's look at the command line - run with scripts/cli-demo.sh, which makes the
# repo in it and runs this in VHS's container.
Output cli-dark.gif

Set Shell bash
Set FontSize 17
Set Width 1360
Set Height 720
Set Padding 24
Set TypingSpeed 40ms
Set Framerate 20
Set Theme "OneHalfDark"

Env HOME "/home/you"
Env PATH "/demo-bin:/usr/local/bin:/usr/bin:/bin"

Hide
Type "cd ~ && clear"
Enter
Sleep 500ms
Show

Type "cat src/shop/ROADMAP.md    # a plan with column names of its own"
Sleep 300ms
Enter
Sleep 4s

Ctrl+L
Type "overwatch init ~/src/shop --out overwatch.yaml    # look at the repo, write the config"
Sleep 300ms
Enter
Sleep 1s
Type "grep -v '^#' overwatch.yaml"
Sleep 300ms
Enter
Sleep 6s

Ctrl+L
Type "overwatch check overwatch.yaml    # what was read, and what couldn't be"
Sleep 300ms
Enter
Sleep 6s

Ctrl+L
Type "OVERWATCH_CONFIG=overwatch.yaml overwatch serve    # open http://127.0.0.1:8080"
Sleep 300ms
Enter
Sleep 3s
