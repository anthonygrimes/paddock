# add NAME ID BRANCH COMMIT makes a project from the bundle on stdin. It is
# built in a folder of its own and moved into place only once it is complete.
# That folder is not in ~/projects, where any name may be a project's.
set -eu
name=$1 id=$2 branch=$3 commit=$4
projects=$HOME/projects
tmp=$HOME/.paddock/adding-$id
repo=$tmp/$name

trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
mkdir -p "$projects" "$HOME/.paddock"
mkdir "$tmp"
cat >"$tmp/bundle"

format=sha1
if [ ${#commit} = 64 ]; then format=sha256; fi
git init --quiet --object-format=$format "$repo"
cd "$repo"
git symbolic-ref HEAD "refs/heads/$branch"
git fetch --quiet --no-tags --no-recurse-submodules --no-write-fetch-head \
	"$tmp/bundle" "+refs/heads/$branch:refs/remotes/host/$branch"
if [ "$(git rev-parse "refs/remotes/host/$branch")" != "$commit" ]; then
	echo "paddock: moved"
	exit 0
fi
git update-ref "refs/heads/$branch" "$commit"
git reset --quiet --hard
echo "$id" >.git/paddock-add

# Moving the folder under its own name fails if there is a project there: mv
# would otherwise move it inside that one.
cd "$projects"
if ! mv "$repo" "$projects/"; then
	if [ -e "$projects/$name" ]; then
		echo "paddock: exists"
		exit 0
	fi
	exit 1
fi
echo "paddock: added"
