#!/usr/bin/env bash
# S1a-T10, process-level part: observe the S1a test binary with strace inside
# a network namespace that has only a loopback interface, once as a positive
# control (it must reach for a non-loopback address and for DNS) and once for
# the whole suite (it must not).
#
# Without a usable namespace or strace the part is NOT_RUN. With
# MCPDECL_REQUIRE_NETOBS=1 (set in CI) that is a failure, never a pass.
set -euo pipefail

cd "$(dirname "$0")/.."

not_run() {
  echo "NOT_RUN: $1"
  if [ "${MCPDECL_REQUIRE_NETOBS:-0}" = "1" ]; then
    echo "MCPDECL_REQUIRE_NETOBS=1: an unavailable observation fails" >&2
    exit 1
  fi
  exit 0
}

command -v strace >/dev/null 2>&1 || not_run "strace is not installed"
command -v unshare >/dev/null 2>&1 || not_run "unshare is not installed"
command -v ip >/dev/null 2>&1 || not_run "ip is not installed"
SUDO=""
if [ "$(id -u)" != "0" ]; then
  command -v sudo >/dev/null 2>&1 || not_run "not root and sudo is not installed"
  SUDO="sudo -n"
fi
$SUDO unshare --net true >/dev/null 2>&1 || not_run "cannot create a network namespace"

tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT

go test -c -o "$tmp/s1a.test" ./s1a
go build -o "$tmp/check" ./netobs/cmd/check

observe() {
  # $1 trace file, remaining: environment assignments and the test command.
  local trace="$1"
  shift
  (cd s1a && $SUDO unshare --net sh -c '
    ip link set lo up
    trace="$1"; shift
    exec strace -f -qq -e trace=connect,sendto,sendmsg -o "$trace" "$@"
  ' sh "$trace" env GODEBUG=netdns=go "$@")
  $SUDO chmod a+r "$trace"
}

echo "S1a-T10: positive control"
observe "$tmp/control.trace" MCPDECL_POSITIVE_CONTROL=1 "$tmp/s1a.test" -test.run '^TestNetobsPositiveControl$' -test.count=1

echo "S1a-T10: full suite"
observe "$tmp/suite.trace" MCPDECL_SKIP_BUILDLEVEL=1 "$tmp/s1a.test" -test.count=1

"$tmp/check" "$tmp/control.trace" "$tmp/suite.trace"
