# Records docs/public/review.gif, which shows how to review changes.
#
#   vhs assets/review.tape
#
# Run it from the root of the repository, with paddock on your PATH and the default
# instance running. It adds a project called "shop-demo" to that instance, and
# removes it at the end.

Output docs/public/review.gif

Require paddock
Require git

Set Shell bash
Set Width 1400
Set Height 760
Set FontSize 20
Set Padding 24
Set Framerate 20
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WaitTimeout 2m

# A throwaway repository, which ignores your own git configuration.
Hide
Type `export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 PS1='\[\e[1;34m\]~/shop-demo\[\e[0m\] $ '; unset NO_COLOR` Enter
Type `cd "$(mktemp -d)" && git init -qb main shop-demo && cd shop-demo` Enter
Type `git config user.name demo && git config user.email demo@example.com` Enter
Type `printf 'module shop\n\ngo 1.27\n' >go.mod` Enter
Type `printf '# Shop\n\nA small shop.\n' >README.md` Enter
Type `printf 'test:\n\tgo test ./...\n' >Makefile` Enter
Type `printf 'package shop\n\n// Total returns the price of everything in a cart.\nfunc Total(prices []int) int {\n\ttotal := 0\n\tfor _, p := range prices {\n\t\ttotal += p\n\t}\n\treturn total\n}\n' >cart.go` Enter
Type `git add . && git commit -qm "Initial commit" && paddock project add && clear && echo added` Enter
Wait+Screen /^added\n/

# What a coding agent might do in the VM.
Type `cat >../work.sh <<'END'` Enter
Type `cd ~/projects/shop-demo || exit` Enter
Type `git config user.name agent; git config user.email agent@example.com` Enter
Type `printf 'test:\n\tgo test -race ./...\n\ncover:\n\tgo test -cover ./...\n' >Makefile` Enter
Type `printf 'package shop\n\n// Total returns the price of everything in a cart, less a discount in percent.\nfunc Total(prices []int, discount int) int {\n\ttotal := 0\n\tfor _, p := range prices {\n\t\ttotal += p\n\t}\n\treturn total * (100 - discount) / 100\n}\n' >cart.go` Enter
Type `printf 'package shop\n\nimport "testing"\n\nfunc TestTotal(t *testing.T) {\n\tif got := Total([]int{100, 300}, 25); got != 300 {\n\t\tt.Errorf("Total = %%d, want 300", got)\n\t}\n}\n' >cart_test.go` Enter
Type `printf '# Shop\n\nA small shop, with discounts.\n' >README.md` Enter
Type `git add . && git commit -qm "Add discounts"` Enter
Type `END` Enter
Type `paddock instance connect <../work.sh; clear; echo ready` Enter
Wait+Screen /^ready\n/
Type "clear" Enter
Sleep 500ms
Show

Type "paddock project review" Sleep 300ms Enter
Wait+Screen /0\/4 accepted/
Sleep 3s

# Read the flagged file, and accept it. The next file opens by itself.
Down
Wait+Screen /cover:/
Sleep 2500ms

# Move to the changes and back. The keys at the bottom follow.
Tab
Wait+Screen /to files/
Sleep 2s
Tab
Wait+Screen /to changes/
Sleep 1s
Type "a"
Wait+Screen /1\/4 accepted/
Sleep 2s

# Have a look at the other files, and come back.
Down
Sleep 1500ms
Down
Sleep 1500ms
Up@600ms 2
Sleep 1s

# Reject a file, and think better of it.
Type "r"
Wait+Screen /1 rejected/
Sleep 2s
Up
Sleep 1s
Type "u"
Sleep 1s
Type "a"
Wait+Screen /2\/4 accepted/
Sleep 1500ms
Type "a"
Wait+Screen /3\/4 accepted/
Sleep 1500ms
Type "a"
Wait+Screen /4\/4 accepted/
Sleep 2s

Enter
Wait+Screen /Pull 1 commit as/
Sleep 2s
Type "y"
Wait+Screen /git merge/
Sleep 2500ms
Type "git merge paddock/main" Sleep 300ms Enter
Wait+Screen /4 files changed/
Sleep 3s

Hide
Type "clear; paddock project remove shop-demo --yes; echo all gone" Enter
Wait+Screen /\nall gone/
