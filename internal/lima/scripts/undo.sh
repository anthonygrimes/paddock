# undo NAME ID removes whatever add.sh made with ID, even if it is still running,
# and nothing else.
name=$1 id=$2
projects=$HOME/projects
rm -rf "$HOME/.paddock/adding-$id" || rm -rf "$HOME/.paddock/adding-$id"
if [ "$(cat "$projects/$name/.git/paddock-add" 2>/dev/null)" = "$id" ]; then
	rm -rf "$projects/${name:?}"
fi
