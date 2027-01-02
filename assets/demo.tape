# Records docs/public/demo.gif, the paddock workflow shown in the README.
#
#   vhs assets/demo.tape
#
# Run it from the root of the repository, with paddock on your PATH. It creates
# a real VM as the default instance, so it needs there to be none called
# "paddock" yet, and leaves it stopped. Afterwards, remove it with
# "paddock instance destroy".
#
# The first boot takes minutes and only shows a spinner, so it is cut: recording is
# hidden until the VM is up.

Output docs/public/demo.gif

Require paddock
Require git

Set Shell bash
Set Width 1200
Set Height 560
Set FontSize 20
Set Padding 24
Set Framerate 20
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WaitTimeout 15m

# A throwaway repository, which ignores your own git configuration.
Hide
Type `export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PS1='\[\e[1;34m\]~/hello\[\e[0m\] $ '` Enter
Type `cd "$(mktemp -d)" && git init -qb main hello && cd hello` Enter
Type `git config user.name demo && git config user.email demo@example.com` Enter
Type `printf 'module hello\n\ngo 1.27\n' >go.mod` Enter
Type `printf 'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("Hello")\n}\n' >main.go` Enter
Type `git add . && git commit -qm "Initial commit" && clear && echo ready` Enter
Wait+Screen /ready\n/
Type "clear" Enter
Sleep 500ms
Show

Type "# Choose what goes in a VM" Enter
Type "paddock instance create" Sleep 300ms Enter
Wait+Screen /CPUs/
Sleep 1s
Enter@400ms 3
Wait+Screen /Languages/
Sleep 900ms
Enter
Wait+Screen /Build tools/
Sleep 900ms
Enter
Wait+Screen /AI tooling/
Sleep 900ms
Enter
Wait+Screen /Containers and browsers/
Sleep 900ms
Enter
Wait+Screen /Save as a preset/
Sleep 1500ms
Enter
Sleep 500ms
Enter
Wait+Screen /Created instance/
Sleep 1s
Type "# Boot it (the first boot takes a few minutes, cut here)" Enter
Type "paddock instance start" Sleep 300ms Enter
Sleep 1500ms
Hide
Wait+Screen /Started instance/
Show
Sleep 1500ms

Type "clear" Enter
Type "# Send it the current branch" Enter
Type "paddock project add" Sleep 300ms Enter
Wait+Screen /Added project/
Sleep 1500ms

Type "# Work in the VM, or let a coding agent do it" Enter
Type "paddock instance connect" Sleep 300ms Enter
Wait+Screen /@lima-paddock/
Sleep 700ms
Type "cd ~/projects/hello" Enter
Type `sed -i 's/Hello/Howdy/' main.go` Enter
Type "go run ." Sleep 300ms Enter
Wait+Screen /\nHowdy/
Sleep 1s
Type `git commit -am "Update greeting"` Sleep 300ms Enter
Wait+Screen /1 file changed/
Sleep 1200ms
Type "exit" Enter
Sleep 700ms

Type "clear" Enter
Type "# Review the commits before they reach your repository" Enter
Type "paddock project review" Sleep 300ms Enter
Wait+Screen /0\/1 accepted/
Sleep 2500ms
Down
Wait+Screen /\+.*Howdy/
Sleep 3s
Type "a"
Wait+Screen /1\/1 accepted/
Sleep 1s
Enter
Wait+Screen /Pull 1 commit as/
Sleep 1s
Type "y"
Wait+Screen /git merge/
Sleep 2500ms

Type "clear" Enter
Type "# Bring the accepted changes into your branch" Enter
Type "git merge paddock/main" Sleep 300ms Enter
Wait+Screen /1 file changed/
Sleep 1s
Type "go run ." Sleep 300ms Enter
Wait+Screen /\nHowdy/
Sleep 1500ms

Type "# Shut the VM down; its disk is kept" Enter
Type "paddock instance stop" Sleep 300ms Enter
Sleep 1s
Hide
Wait+Screen /Stopped instance/
Show
Sleep 3s
