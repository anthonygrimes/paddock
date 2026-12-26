# import NAME BRANCH answers with a bundle of a project's files, as a single
# commit without any history. If BRANCH is "-" they are the files as they are now,
# without ignored ones, and there need not be a repository. Otherwise they are
# those in BRANCH's last commit. It changes nothing in the project.
set -eu
name=$1 branch=$2
export GIT_CEILING_DIRECTORIES="$HOME/projects" GIT_NO_REPLACE_OBJECTS=1 GIT_OPTIONAL_LOCKS=0
command -v git >/dev/null 2>&1 || { echo "paddock: no_git"; exit 0; }
[ -d "$HOME/projects/$name" ] || { echo "paddock: absent"; exit 0; }
cd "$HOME/projects/$name"

mkdir -p "$HOME/.paddock"
tmp=$(mktemp -d "$HOME/.paddock/importing-XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
mkdir "$tmp/objects"

# The index that is written is a copy, and so is every new object. Hooks and
# settings that would write to the project's repository are turned off.
add() {
	GIT_INDEX_FILE=$tmp/index git "$@" -c core.hooksPath=/dev/null -c core.fsmonitor=false \
		-c core.splitIndex=false -c advice.addEmbeddedRepo=false add --all . >&2 &&
		tree=$(GIT_INDEX_FILE=$tmp/index git "$@" -c core.hooksPath=/dev/null \
			-c core.splitIndex=false write-tree)
}

on=- head=- format=sha1 tree=
# If there is a repository that git cannot read, fail instead of ignoring it.
if [ -e .git ] || git rev-parse --git-dir >/dev/null 2>&1; then
	format=$(git rev-parse --show-object-format)
	objects=$(git rev-parse --path-format=absolute --git-path objects)
	git init --quiet --bare --template= --object-format="$format" "$tmp/repo"
	printf '%s\n' "$tmp/objects" "$objects" >"$tmp/repo/objects/info/alternates"
	if [ "$branch" != - ]; then
		on=refs/heads/$branch
		head=$(git rev-parse --verify --quiet "$on^{commit}") || { echo "paddock: missing"; exit 0; }
		tree=$(git rev-parse --verify "$head^{tree}")
	else
		on=$(git symbolic-ref --quiet HEAD) || on=-
		head=$(git rev-parse --verify --quiet "HEAD^{commit}") || head=-
		# Starting from the index keeps files that are ignored but tracked. Git
		# compares its time with those of the files, so that has to stay the same.
		index=$(git rev-parse --path-format=absolute --git-path index)
		if [ -f "$index" ]; then cp -p "$index" "$tmp/index"; fi
		export GIT_OBJECT_DIRECTORY="$tmp/objects" GIT_ALTERNATE_OBJECT_DIRECTORIES="$objects"
		add --literal-pathspecs || { echo "paddock: unreadable"; exit 0; }
		unset GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
	fi
elif [ "$branch" != - ]; then
	echo "paddock: missing"
	exit 0
else
	git init --quiet --bare --template= --object-format=$format "$tmp/repo"
	add --git-dir="$tmp/repo" --work-tree=. || { echo "paddock: unreadable"; exit 0; }
fi

export GIT_DIR="$tmp/repo"
if [ -z "$(git ls-tree "$tree")" ]; then
	echo "paddock: empty"
	exit 0
fi
commit=$(GIT_AUTHOR_NAME=paddock GIT_AUTHOR_EMAIL=paddock@localhost GIT_AUTHOR_DATE='@0 +0000' \
	GIT_COMMITTER_NAME=paddock GIT_COMMITTER_EMAIL=paddock@localhost GIT_COMMITTER_DATE='@0 +0000' \
	git -c commit.gpgSign=false commit-tree -m "files of $name" "$tree")
git update-ref refs/heads/import "$commit"
echo "paddock: bundle ${on#refs/heads/} $head $format"
git bundle create --quiet - refs/heads/import
