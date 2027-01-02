# Records docs/public/create.gif, which shows how to create an instance.
#
#   vhs assets/create.tape
#
# Run it from the root of the repository, with paddock on your PATH. It creates
# two VMs, "web" and "web-two", without starting them, and destroys them at the
# end. Its presets are kept in a temporary folder, away from yours.

Output docs/public/create.gif

Require paddock

Set Shell bash
Set Width 1200
Set Height 640
Set FontSize 20
Set Padding 24
Set Framerate 20
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WaitTimeout 5m

Hide
Type `export XDG_CONFIG_HOME="$(mktemp -d)" PS1='\[\e[1;34m\]~\[\e[0m\] $ '` Enter
Type "unset NO_COLOR; clear" Enter
Sleep 500ms
Show

Type "paddock instance create web" Sleep 300ms Enter
Wait+Screen /CPUs/
Sleep 1200ms
Down
Sleep 500ms
Backspace 1
Type "12"
Sleep 700ms
Down
Sleep 500ms
Enter

Wait+Screen /Languages/
Sleep 1s
Down 1
Sleep 300ms
Space
Sleep 1s
Enter

Wait+Screen /Build tools/
Sleep 800ms
Down 1
Sleep 300ms
Space
Sleep 800ms
Enter

Wait+Screen /AI tooling/
Sleep 800ms
Down@300ms 2
Space
Sleep 1s
Enter

Wait+Screen /Containers and browsers/
Sleep 1200ms
Enter

Wait+Screen /Save as a preset/
Sleep 2s
Type "web"
Sleep 800ms
Enter
Sleep 1s
Enter
Wait+Screen /Created instance/
Sleep 3s

Type "clear" Enter
Type "# Create another one like it, without the questions" Enter
Type "paddock preset list" Sleep 300ms Enter
Wait+Screen /web +4 CPUs/
Sleep 1s
Type "paddock instance create web-two --preset web" Sleep 300ms Enter
Wait+Screen /Created instance "web-two"/
Sleep 3s

Hide
Type "clear; paddock instance destroy web --confirm web; paddock instance destroy web-two --confirm web-two; echo all gone" Enter
Wait+Screen /\nall gone/
