# delete NAME deletes a project, with everything in it.
set -eu
rm -rf -- "$HOME/projects/${1:?}"
