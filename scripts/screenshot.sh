#!/usr/bin/env bash
# Saves a PNG of a screen of the app, with made-up paired computers, with no phone or emulator. Works in cloud
# sessions too. Look at the PNG with the Read tool.
#
#   scripts/screenshot.sh [SCREEN] [--tap LABEL]... [--dark] [--out FILE]
#
#   SCREEN       home (default), new (nothing paired yet)
#   --tap LABEL  then tap the button with this text; repeat to go deeper. A label that isn't
#                there fails with the list of what is.
#   --out FILE   default: build/screenshots/SCREEN.png
set -euo pipefail
cd "$(dirname "$(realpath "$0")")/.."

screen=home dark=0 out="" taps=()
while (($#)); do
  case "$1" in
    --tap) taps+=("${2:?--tap needs a label}"); shift ;;
    --out) out=$(realpath -m "${2:?--out needs a file}"); shift ;;
    --dark) dark=1 ;;
    -h|--help) sed -n '2,/^set -/{/^set -/!p}' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    -*) echo "unknown option: $1" >&2; exit 2 ;;
    *) screen=$1 ;;
  esac
  shift
done
[[ "$screen" == home || "$screen" == new ]] || { echo "unknown screen: $screen (see --help)" >&2; exit 2; }
out=${out:-$PWD/build/screenshots/$screen.png}
mkdir -p "$(dirname "$out")"
rm -f "$out"

if [ "${CLAUDE_CODE_REMOTE:-}" = true ] && [ ! -f local.properties ]; then scripts/cloud-sdk.sh; fi
[ -d /usr/lib/jvm/java-21-openjdk ] && export JAVA_HOME=${JAVA_HOME:-/usr/lib/jvm/java-21-openjdk}
SHOT_TAPS=$(printf '%s\n' ${taps[@]+"${taps[@]}"})
export SHOT_TAPS SHOT_OUT=$out SHOT_DARK=$dark SHOT_SCREEN=$screen
# One Gradle build at a time on this machine, whichever app it's for.
lock=$HOME/.cache/phantom-android-gradle.lock
mkdir -p "$(dirname "$lock")"
if ! log=$(flock "$lock" ./gradlew :app:testDebugUnitTest --tests '*.Screenshot' --rerun --no-daemon -q 2>&1) || [ ! -s "$out" ]; then
  report=$(ls app/build/test-results/testDebugUnitTest/*Screenshot.xml 2>/dev/null || true)
  { [ -n "$report" ] && rg -oN -m1 '<failure message="[^"]*' "$report" 2>/dev/null | sed 's/^<failure message="//; s/&quot;/"/g' | cut -c1-600; } || printf '%s\n' "$log" | grep -v '^w: ' | tail -30
  echo "error: no screenshot saved" >&2
  exit 1
fi
echo "$out"
