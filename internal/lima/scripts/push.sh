# push NAME BRANCH COMMIT updates a project from the bundle on stdin. The branch
# only ever moves forward, and only if that loses no changes.
set -eu
name=$1 branch=$2 commit=$3
projects=$HOME/projects
export GIT_CEILING_DIRECTORIES="$projects"

mkdir -p "$HOME/.paddock"
tmp=$(mktemp -d "$HOME/.paddock/pushing-XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
cat >"$tmp/bundle"

cd "$projects/$name"
local=refs/heads/$branch host=refs/remotes/host/$branch
if [ "$(git bundle list-heads "$tmp/bundle" "$local")" != "$commit $local" ]; then
	echo "paddock: moved"
	exit 0
fi
git fetch --quiet --no-tags --no-recurse-submodules --no-write-fetch-head \
	"$tmp/bundle" "+$local:$host"

if git rev-parse --verify --quiet "$local" >/dev/null; then
	if git merge-base --is-ancestor "$host" "$local"; then
		echo "paddock: up_to_date"
		exit 0
	fi
	if ! git merge-base --is-ancestor "$local" "$host"; then
		echo "paddock: diverged"
		exit 0
	fi
fi
if [ "$(git symbolic-ref --quiet HEAD || :)" = "$local" ]; then
	git merge --quiet --ff-only "$host" >&2 || { echo "paddock: blocked"; exit 0; }
else
	# This refuses to move a branch that another worktree has checked out.
	git fetch --quiet --no-tags --no-recurse-submodules --no-write-fetch-head \
		. "$host:$local" || { echo "paddock: blocked"; exit 0; }
fi
echo "paddock: pushed"
