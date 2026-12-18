#!/usr/bin/env bash
# Clone, pin-checkout, and release-build snadrus/simcore into third_party/simcore.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PIN="$ROOT/third_party/simcore.pin"
SRC="$ROOT/third_party/simcore"
BIN_DIR="$ROOT/bin"
BIN="$BIN_DIR/simcore"

# shellcheck disable=SC1090
source "$PIN"

mkdir -p "$BIN_DIR" "$(dirname "$SRC")"

if [[ ! -d "$SRC/.git" ]]; then
  rm -rf "$SRC"
  git clone --filter=blob:none "$SIMCORE_REPO" "$SRC"
fi

git -C "$SRC" fetch --depth 1 origin "$SIMCORE_COMMIT"
git -C "$SRC" checkout --force --detach "$SIMCORE_COMMIT"

export PATH="${CARGO_HOME:-$HOME/.cargo}/bin:/usr/local/cargo/bin:${PATH:-}"
if ! command -v cargo >/dev/null 2>&1; then
  echo "cargo not found; install Rust 1.85+ to build simcore" >&2
  exit 1
fi

cargo build --release -p simcore-cli --manifest-path "$SRC/Cargo.toml"
install -m 755 "$SRC/target/release/simcore" "$BIN"
echo "simcore ready: $BIN ($( "$BIN" help 2>&1 | head -1 ))"
echo "pinned: $SIMCORE_REPO @$SIMCORE_COMMIT"
