# status NAME LIMIT BRANCH COMMIT... describes the branches of a project, or only
# BRANCH unless it is "-": their tips, how many commits they have that are not in
# the history of any COMMIT, and the first LIMIT of those. It only reads.
set -eu
name=$1 limit=$2 only=$3
shift 3
export GIT_CEILING_DIRECTORIES="$HOME/projects" GIT_NO_REPLACE_OBJECTS=1
cd "$HOME/projects/$name"

# Leave out the commits that this project does not have.
for commit; do
	shift
	if git cat-file -e "$commit^{commit}" 2>/dev/null; then set -- "$@" "^$commit"; fi
done
pattern=refs/heads/
if [ "$only" != - ]; then pattern=refs/heads/$only; fi
git for-each-ref --format='%(objectname) %(refname)' "$pattern" | while read -r tip ref; do
	# A pattern also matches the branches below it.
	if [ "$only" != - ] && [ "$ref" != "$pattern" ]; then continue; fi
	count=$(git rev-list --count "$tip" "$@")
	echo "paddock: branch ${ref#refs/heads/} $tip $count"
	if [ "$count" != 0 ]; then
		git log --max-count="$limit" --no-show-signature --no-color --no-decorate \
			--format='paddock: commit %H %s' "$tip" "$@" | LC_ALL=C cut -c 1-500
	fi
done
on=$(git symbolic-ref --quiet HEAD) || on=-
status=$(git status --porcelain --untracked-files=all)
changes=0
if [ -n "$status" ]; then changes=$(printf '%s\n' "$status" | grep -c ''); fi
echo "paddock: end ${on#refs/heads/} $changes"
