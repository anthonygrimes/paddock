# branches NAME prints a line for every branch of a project.
set -eu
export GIT_CEILING_DIRECTORIES="$HOME/projects"
cd "$HOME/projects/$1"
git for-each-ref --format='paddock: branch %(refname)' refs/heads/
echo "paddock: listed"
