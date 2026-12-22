# review NAME BRANCH COMMIT... answers with a bundle of what BRANCH has that is
# not in the history of any COMMIT. BRANCH is "-" for the one checked out. It
# only reads the project.
set -eu
name=$1 branch=$2
shift 2
export GIT_CEILING_DIRECTORIES="$HOME/projects" GIT_NO_REPLACE_OBJECTS=1
cd "$HOME/projects/$name"

if [ "$branch" = - ]; then
	head=$(git symbolic-ref --quiet HEAD) || { echo "paddock: detached"; exit 0; }
	branch=${head#refs/heads/}
fi
ref=refs/heads/$branch
tip=$(git rev-parse --verify --quiet "$ref^{commit}") || { echo "paddock: missing $branch"; exit 0; }

# Leave out the commits that this project does not have.
for commit; do
	shift
	if git cat-file -e "$commit^{commit}" 2>/dev/null; then set -- "$@" "^$commit"; fi
done
if [ "$(git rev-list --count "$tip" "$@")" = 0 ]; then
	echo "paddock: empty $branch $tip"
	exit 0
fi
echo "paddock: bundle $branch"
exec git bundle create --quiet - "$ref" "$@"
