# shellcheck shell=bash
# Sourced by publish's steps that reach the repository with the github-token, given as GIT_TOKEN.
# It takes the token out of the environment: from here on only git run through github_git gets it,
# not the tools a step runs besides (release-plz update builds third-party crates).
github_token=${GIT_TOKEN:-}
unset GIT_TOKEN
github_server=${GITHUB_SERVER_URL%/}

# github_git <args>: git against $GITHUB_SERVER_URL with the github-token, which stays out of the
# command line and the URL. git asks this credential helper, which reads the token from its
# environment, only when the server wants credentials, as it used the token in the URL: credentials
# actions/checkout persisted (an extra header) still go first. Both the reset of the helper list
# and the helper are set for the server's URL alone, and the helper answers only for that scheme
# and host, so a request to any other host (a submodule's, a redirect's) never gets the token.
# Callers pass --no-recurse-submodules to fetch and push.
github_git() {
  GIT_TOKEN=$github_token GITHUB_GIT_SERVER=$github_server GIT_CONFIG_COUNT=2 \
    GIT_CONFIG_KEY_0="credential.$github_server.helper" GIT_CONFIG_VALUE_0='' \
    GIT_CONFIG_KEY_1="credential.$github_server.helper" \
    GIT_CONFIG_VALUE_1='!f() { test "$1" = get || return 0; protocol=; host=; while IFS== read -r key value; do case $key in protocol) protocol=$value ;; host) host=$value ;; esac; done; test "$protocol://$host" = "$GITHUB_GIT_SERVER" || return 0; echo username=x-access-token; echo "password=$GIT_TOKEN"; }; f' \
    git "$@"
}
