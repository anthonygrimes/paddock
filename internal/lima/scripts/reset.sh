# reset NAME BRANCH COMMIT ID EXPECT makes a project match what the host has: it
# checks out BRANCH at COMMIT, from the bundle on stdin, and deletes changes that
# are not committed. Ignored files and other branches stay. Commits that nothing
# else keeps are saved under refs/paddock/backup/ID/.
#
# If EXPECT is "-" it changes nothing, and describes what would be lost and the
# project's state. Otherwise EXPECT is that state, which must not have changed.
# The state covers the contents of all changes, as they cannot be recovered.
set -eu
name=$1 branch=$2 commit=$3 id=$4 expect=$5
projects=$HOME/projects
export GIT_CEILING_DIRECTORIES="$projects" GIT_NO_REPLACE_OBJECTS=1
cd "$projects/$name"
local=refs/heads/$branch host=refs/remotes/host/$branch

look() {
	tip=$(git rev-parse --verify --quiet "$local^{commit}") || tip=-
	head=$(git rev-parse --verify --quiet "HEAD^{commit}") || head=-
	on=$(git symbolic-ref --quiet HEAD) || on=-
	# Naming the untracked files to show overrides the project's own setting.
	status=$(git status --porcelain --untracked-files=all)
	state=$({
		printf '%s\n' "$tip" "$head" "$on" "$status"
		git diff --cached --binary --no-ext-diff --no-textconv
		git diff --binary --no-ext-diff --no-textconv
		# A path is a folder if it is a repository of its own.
		git ls-files -z --others --exclude-standard | xargs -0 sh -c '
			for path; do
				find "./$path" -type f -exec cksum {} + -o -type l -exec ls -l {} +
			done' paddock
	} | git hash-object --stdin)
}
look

# Git does not move a branch that another worktree has checked out.
trees=$(git worktree list --porcelain | grep -Fxc "branch $local") || trees=0
if [ "$on" = "$local" ] && [ "$trees" -gt 0 ]; then trees=$((trees - 1)); fi
if [ "$trees" -gt 0 ]; then
	echo "paddock: in_use"
	exit 0
fi

# The tips to lose: the branch's, and that of a detached HEAD.
set --
if [ "$tip" != - ]; then set -- "$tip"; fi
if [ "$on" = - ] && [ "$head" != - ]; then set -- "$@" "$head"; fi

if [ "$expect" = - ]; then
	commits=0 changes=0
	if [ $# -gt 0 ]; then
		commits=$(git rev-list --count "$@" --not --remotes=host)
		git log --max-count=20 --no-show-signature --no-color --no-decorate \
			--format='paddock: commit %h %s' "$@" --not --remotes=host
	fi
	if [ -n "$status" ]; then
		changes=$(printf '%s\n' "$status" | grep -c '')
		printf '%s\n' "$status" | head -n 50 | sed 's/^/paddock: change /'
	fi
	echo "paddock: state $state $commits $changes $tip $on"
	exit 0
fi
if [ "$state" != "$expect" ]; then
	echo "paddock: changed"
	exit 0
fi

mkdir -p "$HOME/.paddock"
tmp=$(mktemp -d "$HOME/.paddock/resetting-XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
cat >"$tmp/bundle"
if [ "$(git bundle list-heads "$tmp/bundle" "$local")" != "$commit $local" ]; then
	echo "paddock: moved"
	exit 0
fi

# Receiving the bundle may have taken a while, so look again.
look
if [ "$state" != "$expect" ]; then
	echo "paddock: changed"
	exit 0
fi

# Before host/BRANCH moves, which may be all that keeps what the host once sent.
saved=0
for old; do
	git update-ref "refs/paddock/backup/$id/$old" "$old"
	saved=1
done
git fetch --quiet --no-tags --no-recurse-submodules --no-write-fetch-head \
	"$tmp/bundle" "+$local:$host"
for old; do
	if git merge-base --is-ancestor "$old" "$host"; then
		git update-ref -d "refs/paddock/backup/$id/$old"
	fi
done
if [ -z "$(git for-each-ref "refs/paddock/backup/$id/")" ]; then saved=0; fi

# Clean first, while the files that are ignored are the same as in the list that
# the user saw.
git clean --quiet -d --force --force
git -c core.hooksPath=/dev/null checkout --quiet --force --no-track -B "$branch" "$host"
git rebase --quit >/dev/null 2>&1 || :
left=$(git status --porcelain --untracked-files=all | grep -c '') || left=0
echo "paddock: reset $saved $left"
