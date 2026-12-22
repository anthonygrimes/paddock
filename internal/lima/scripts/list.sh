# list prints a line for every folder in ~/projects, with the branch that is
# checked out in it. There may be none, or no repository at all.
export LC_ALL=C # for the range of letters below
export GIT_CEILING_DIRECTORIES="$HOME/projects"
# The last two patterns are for names that start with dots, without . and ..
for dir in "$HOME"/projects/*/ "$HOME"/projects/.[!.]*/ "$HOME"/projects/..?*/; do
	[ -d "$dir" ] || continue # a pattern that matches nothing stays as it is
	dir=${dir%/}
	name=${dir##*/}
	case $name in *[!A-Za-z0-9._-]*) continue ;; esac # not a project's name
	if head=$(git -C "$dir" symbolic-ref --quiet HEAD 2>/dev/null); then
		echo "paddock: branch $name $head"
	elif git -C "$dir" rev-parse --verify --quiet HEAD >/dev/null 2>&1; then
		echo "paddock: detached $name"
	else
		echo "paddock: unknown $name"
	fi
done
echo "paddock: listed"
