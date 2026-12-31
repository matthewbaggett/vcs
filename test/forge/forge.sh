#!/usr/bin/env bash
# Bring up a throwaway Forgejo or Gitea, run the live suite on it, and remove it.
# Linux only. See docs/Live-Tests.md.
#
#   test/forge/forge.sh test <forgejo|gitea> [version] [-- go test flags]
#   test/forge/forge.sh matrix
#   test/forge/forge.sh up <forgejo|gitea> [version]
#   test/forge/forge.sh down [forgejo|gitea]
set -euo pipefail

FORGES="forgejo gitea"

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
export FORGE_STATE="$here/.state"

die() {
  echo "forge: $*" >&2
  exit 1
}

usage() {
  sed -n '5,8s/^# *//p' "${BASH_SOURCE[0]}" >&2
  exit 64
}

# versions lists what `matrix` runs. Add a version here.
versions() {
  case $1 in forgejo) echo 15 17 ;; gitea) echo 1.26 1.27 ;; esac
}

# address, cli and version_var are all that differ between the forges. A new forge adds one
# line to each and to versions, one service to compose.yml, and its name to FORGES.
address() {
  case $1 in forgejo) echo 127.0.0.2 ;; gitea) echo 127.0.0.3 ;; *) die "no forge named $1" ;; esac
}
cli() {
  case $1 in forgejo) echo forgejo ;; gitea) echo gitea ;; esac
}
version_var() {
  case $1 in forgejo) echo FORGEJO_VERSION ;; gitea) echo GITEA_VERSION ;; esac
}

# In a CI job, FORGE_CI=1. FORGE_RUN then keeps jobs that share one Docker apart.
project() {
  local run=${FORGE_RUN:-}
  # A Compose project name takes no dot, and a version has one.
  echo "vcs-forge-$1${run:+-${run//./}}"
}

compose() {
  local forge=$1 files=(-f "$here/compose.yml")
  shift
  [ -z "${FORGE_CI:-}" ] || files+=(-f "$here/compose.ci.yml")
  docker compose -p "$(project "$forge")" "${files[@]}" "$@"
}

down() {
  local forge=$1
  if [ -n "${FORGE_CI:-}" ]; then
    [ ! -f "$FORGE_STATE/$forge/proxy.pid" ] || kill "$(cat "$FORGE_STATE/$forge/proxy.pid")" 2>/dev/null || true
    docker network disconnect -f "$(project "$forge")_default" "$(hostname)" >/dev/null 2>&1 || true
  fi
  compose "$forge" down -v --remove-orphans >/dev/null 2>&1 || die "cannot remove $forge"
  rm -rf "${FORGE_STATE:?}/$forge"
}

# run_service starts the runner of a forge, with its settings from the runner folder. A CI job
# cannot mount a folder, so it copies the folder in.
run_service() {
  local forge=$1
  if [ -z "${FORGE_CI:-}" ]; then
    compose "$forge" up -d --no-deps "$forge-runner"
  else
    compose "$forge" create --no-recreate "$forge-runner"
    compose "$forge" cp "$FORGE_STATE/$forge/runner" "$forge-runner:/etc/"
    compose "$forge" start "$forge-runner"
  fi
}

# start_gitea_runner asks Gitea for a registration token. The runner registers with it.
start_gitea_runner() {
  local dir="$FORGE_STATE/gitea/runner"
  mkdir -p "$dir"
  # The runner runs as another user. The token is good for one throwaway server only.
  compose gitea exec -T -u git gitea gitea actions generate-runner-token | tr -d '\r\n' >"$dir/token"
  [ -s "$dir/token" ] || die "gitea gave no runner token"
  chmod 644 "$dir/token"
  run_service gitea
}

# start_forgejo_runner registers a runner with a new secret, then starts it.
start_forgejo_runner() {
  local addr=$1 secret uuid url dir="$FORGE_STATE/forgejo/runner"
  url="https://$addr/"
  # In CI the runner is next to a server that speaks http.
  [ -z "${FORGE_CI:-}" ] || url=http://127.0.0.1:443/
  secret=$(openssl rand -hex 20)
  uuid=$(printf %s "$secret" | compose forgejo exec -T -u git forgejo forgejo forgejo-cli actions register \
    --secret-stdin --scope tester --labels ubuntu-latest --name test | tr -d '\r\n')
  [ -n "$uuid" ] || die "forgejo gave no runner id"
  mkdir -p "$dir"
  # The runner runs as another user. The secret is good for one throwaway server only.
  cat >"$dir/config.yml" <<EOF
runner:
  labels: ["ubuntu-latest:host"]
cache:
  enabled: false
server:
  connections:
    test:
      url: $url
      uuid: $uuid
      token: $secret
EOF
  chmod 644 "$dir/config.yml"
  run_service forgejo
}

# start_proxy joins the job to the network of the server and ends the TLS in the job.
start_proxy() {
  local forge=$1 addr=$2 state="$FORGE_STATE/$1"
  docker network connect "$(project "$forge")_default" "$(hostname)"
  (cd "$here/../.." && go build -tags live -o "$state/proxy" ./test/forge/proxy)
  "$state/proxy" -listen "$addr:443" -upstream "http://$forge:443" \
    -cert "$state/certs/cert.pem" -key "$state/certs/key.pem" >"$state/proxy.log" 2>&1 &
  echo $! >"$state/proxy.pid"
}

# up starts a new server, then makes the user, the token and the scratch repository.
up() {
  local forge=$1 version=${2:-} addr state
  addr=$(address "$forge")
  state="$FORGE_STATE/$forge"
  [ -z "$version" ] || export "$(version_var "$forge")=$version"
  down "$forge"

  mkdir -p "$state/certs"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 \
    -subj /CN=vcs-test-forge -addext "subjectAltName=IP:$addr,DNS:localhost" \
    -keyout "$state/certs/key.pem" -out "$state/certs/cert.pem" 2>/dev/null
  # The server runs as another user. The key protects one throwaway server on loopback.
  chmod 644 "$state/certs/key.pem" "$state/certs/cert.pem"

  compose "$forge" up -d "$forge"
  [ -z "${FORGE_CI:-}" ] || start_proxy "$forge" "$addr"
  local i
  for i in $(seq 1 120); do
    curl -fsS --cacert "$state/certs/cert.pem" "https://$addr/api/v1/version" >/dev/null 2>&1 && break
    [ "$i" -lt 120 ] || {
      compose "$forge" logs --tail 40 "$forge" >&2
      die "$forge did not start"
    }
    sleep 1
  done

  local bin password token
  bin=$(cli "$forge")
  password=$(openssl rand -hex 16)
  compose "$forge" exec -T -u git "$forge" "$bin" admin user create --admin --username tester \
    --password "$password" --email tester@example.test --must-change-password=false >/dev/null
  token=$(compose "$forge" exec -T -u git "$forge" "$bin" admin user generate-access-token \
    --username tester --token-name live --scopes all --raw | tr -d '\r\n')
  [ -n "$token" ] || die "$forge gave no token"

  # The header goes through stdin, so the token is in no process list.
  printf 'header = "Authorization: token %s"\n' "$token" |
    curl -fsS -K - --cacert "$state/certs/cert.pem" -H 'Content-Type: application/json' \
      -d '{"name":"scratch","auto_init":true,"default_branch":"main"}' \
      "https://$addr/api/v1/user/repos" >/dev/null

  # Gitea reruns a job with a token. Forgejo needs a web session, which the stack has none of.
  local session=1 threads=1
  [ "$forge" != forgejo ] || session=0
  # Gitea replies to a review thread and resolves it. Forgejo does neither.
  [ "$forge" != forgejo ] || threads=0

  # Each forge reads its own workflow folder.
  local workflows=".$forge/workflows"
  case $forge in
  forgejo) start_forgejo_runner "$addr" ;;
  gitea) start_gitea_runner ;;
  esac

  (
    umask 077
    cat >"$state/env" <<EOF
export VCS_LIVE_HOST=$addr
export VCS_LIVE_REPO=tester/scratch
export VCS_LIVE_WORKFLOWS=$workflows
export VCS_LIVE_SESSION=$session
export VCS_LIVE_THREADS=$threads
export VCS_TOKEN=$token
export VCS_HOST=$addr
export VCS_NO_KEYRING=1
export SSL_CERT_FILE=$state/certs/cert.pem
export GIT_SSL_CAINFO=$state/certs/cert.pem
EOF
  )
}

# run_suite runs the live suite with a clean environment and an empty home, so the run reads
# no token, login or git setting of the person who starts it.
run_suite() {
  local forge=$1
  shift
  local state="$FORGE_STATE/$forge" home root gocache gomodcache
  home="$state/home"
  root=$(cd "$here/../.." && pwd)
  mkdir -p "$home"
  (cd "$root" && go mod download)
  gocache=$(go env GOCACHE)
  gomodcache=$(go env GOMODCACHE)
  printf '[user]\n\tname = Tester\n\temail = tester@example.test\n[init]\n\tdefaultBranch = main\n' >"$home/.gitconfig"
  (
    cd "$root"
    # shellcheck disable=SC2016 # the inner shell expands the variables
    env -i PATH="$PATH" HOME="$home" GOCACHE="$gocache" GOMODCACHE="$gomodcache" GOFLAGS="${GOFLAGS:-}" \
      bash -c '. "$1"; shift; exec go test -tags live ./live/ -count=1 -timeout 15m "$@"' \
      suite "$state/env" "$@"
  )
}

# red_tests prints each red test of a log. A test that is red only through a subtest is left out.
red_tests() {
  sed -n 's/^ *--- FAIL: \([^ ]*\).*/\1/p' "$1" | LC_ALL=C sort -u |
    awk '{ name[NR] = $0 } END { for (i = 1; i <= NR; i++) { p = 0; for (j = 1; j <= NR; j++) if (index(name[j], name[i] "/") == 1) p = 1; if (!p) print name[i] } }'
}

# check_known compares the red tests of a run with the known differences of that server. A new
# red test is an error. So is a known one that passed, because its line must then go.
check_known() {
  local log=$1 file=$2 code=$3 whole=$4 red known new fixed
  red=$(red_tests "$log")
  known=$(if [ -f "$file" ]; then sed 's/ *#.*//; /^$/d' "$file" | LC_ALL=C sort -u; fi)
  # A build fault or a panic names no test. It is never a known difference.
  if [ "$code" -ne 0 ] && { [ -z "$red" ] || grep -q '^panic:' "$log"; }; then
    die "the suite did not run to its end"
  fi
  new=$(LC_ALL=C comm -23 <(printf '%s\n' "$red" | sed '/^$/d') <(printf '%s\n' "$known" | sed '/^$/d'))
  [ -z "$new" ] || die "new differences on this server:"$'\n'"$new"
  # A run with go test flags can leave tests out, so only a whole run shows that one now passes.
  if [ "$whole" = 1 ]; then
    fixed=$(LC_ALL=C comm -13 <(printf '%s\n' "$red" | sed '/^$/d') <(printf '%s\n' "$known" | sed '/^$/d'))
    [ -z "$fixed" ] || die "these pass now. Remove them from ${file#"$here"/}:"$'\n'"$fixed"
  fi
  [ -z "$red" ] || echo "forge: only the known differences of ${file#"$here"/} are red"
}

test_forge() {
  local forge=$1 version=$2 whole=1 code=0 log
  shift 2
  [ -n "$version" ] || version=$(versions "$forge" | awk '{ print $NF }')
  [ $# -eq 0 ] || [ "$*" = -v ] || whole=0
  trap 'down "$forge"' EXIT
  up "$forge" "$version"
  echo "forge: the live suite on $forge $version"
  log="$FORGE_STATE/$forge/suite.log"
  run_suite "$forge" "$@" 2>&1 | tee "$log" || code=$?
  check_known "$log" "$here/known/$forge-$version" "$code" "$whole"
}

# matrix runs each version of each forge, one after the other, and names each that failed.
matrix() {
  local forge version bad=""
  for forge in $FORGES; do
    for version in $(versions "$forge"); do
      "${BASH_SOURCE[0]}" test "$forge" "$version" || bad="$bad $forge:$version"
    done
  done
  [ -z "$bad" ] || die "the suite has new differences on$bad"
  echo "forge: each version shows its known differences only"
}

cmd=${1:-}
[ $# -eq 0 ] || shift
case $cmd in
test)
  [ $# -ge 1 ] || usage
  forge=$1
  shift
  version=""
  if [ $# -gt 0 ] && [ "$1" != -- ]; then
    version=$1
    shift
  fi
  [ "${1:-}" != -- ] || shift
  address "$forge" >/dev/null
  test_forge "$forge" "$version" "$@"
  ;;
matrix) matrix ;;
up)
  [ $# -ge 1 ] || usage
  address "$1" >/dev/null
  up "$1" "${2:-}"
  echo "forge: $1 is up on https://$(address "$1")/ with the user tester."
  echo "forge: its settings, with the token, are in $FORGE_STATE/$1/env"
  ;;
down)
  for forge in ${1:-$FORGES}; do
    address "$forge" >/dev/null
    down "$forge"
  done
  ;;
*) usage ;;
esac
