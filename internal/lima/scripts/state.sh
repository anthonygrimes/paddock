# state NAME COMMIT BRANCH describes the project called NAME. COMMIT and BRANCH
# are what to look for in it, or "-".
name=$1 commit=$2 branch=$3
dir=$HOME/projects/$name

git=1
command -v git >/dev/null 2>&1 || git=0
if [ ! -e "$dir" ] && [ ! -L "$dir" ]; then
	echo "paddock: absent $git"
	exit 0
fi

has=0 commits=- changes=- tip=- host=- merged=0 ahead=0
# Without this, git would look for a repository above a folder that is not one.
export GIT_CEILING_DIRECTORIES="$HOME/projects"
if [ "$git" = 1 ] && cd "$dir" && git rev-parse --git-dir >/dev/null 2>&1; then
	if git cat-file -e "$commit^{commit}" 2>/dev/null; then has=1; fi
	# --all includes stashes and a detached HEAD.
	commits=$(git rev-list --count --all --not --remotes=host 2>/dev/null) || commits=-
	if status=$(git status --porcelain --untracked-files=all 2>/dev/null); then
		changes=$(printf %s "$status" | grep -c '') || changes=0
	fi
	tip=$(git rev-parse --verify --quiet "refs/heads/$branch^{commit}") || tip=-
	host=$(git rev-parse --verify --quiet "refs/remotes/host/$branch^{commit}") || host=-
	if [ "$tip" != - ] && [ "$host" != - ] && git merge-base --is-ancestor "$host" "$tip"; then
		merged=1
		ahead=$(git rev-list --count "$host..$tip")
	fi
fi
echo "paddock: present $git $has $commits $changes $tip $host $merged $ahead"
