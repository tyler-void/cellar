#!/usr/bin/env bash
# One take of the README demo: cellar alone in kitty, fullscreen in a headless Wayfire, so nothing
# from the desktop (notifications, other windows, the cursor) can get into it. Keys come from
# scripts/demo-drive.py playing a timeline (default scripts/demo-path.txt).
#
#   scripts/demo-take.sh shots     play the path and save its `shot` steps to media-src/shots/
#   scripts/demo-take.sh record    play the path while wf-recorder captures media-src/raw.mkv
#
# Then use scripts/readme-media.sh to check, sheet, still and encode the take.
#
# Geometry: a 1920x1072 output and kitty at 10 pt JetBrains Mono with cell_height -2px give
# 8x16 px cells, 240x67 of them, so each half-block pixel is an 8x8 square and the game renders
# 240x134. The renderer assumes square pixels; other fonts or sizes stretch the picture.
#
# Environment: PATHFILE (timeline), SRC (default media-src), FONT_SIZE (10), CELL_HEIGHT (-2px).
set -euo pipefail

cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
SRC=${SRC:-media-src}
PATHFILE=${PATHFILE:-scripts/demo-path.txt}
mode=${1:-}
[[ $mode == shots || $mode == record ]] || { sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
[[ $mode == record && -e $SRC/raw.mkv ]] && { echo "demo-take: $SRC/raw.mkv exists; move it away first" >&2; exit 1; }

mkdir -p "$SRC"
SRC=$(realpath "$SRC")
go build -o "$SRC/cellar" .

pids=()
cleanup() {
    for ((i = ${#pids[@]} - 1; i >= 0; i--)); do
        kill -INT "${pids[i]}" 2>/dev/null || true
        wait "${pids[i]}" 2>/dev/null || true
    done
    rm -f "$SRC/kitty.sock"
}
trap cleanup EXIT

# A compositor of our own: headless backend, no autostart, no Xwayland, and hide-cursor so its
# pointer (no mouse can move it) is not in the take. It renders on
# the same GPU wf-recorder encodes on, or wf-recorder cannot use DMA-BUF and its fallback fails.
cat >"$SRC/wayfire-headless.ini" <<'EOF'
[core]
plugins = hide-cursor
xwayland = false
background_color = \#000000FF

[hide-cursor]
hide_delay = 1
EOF
env -u WAYLAND_DISPLAY -u DISPLAY WLR_BACKENDS=headless WLR_HEADLESS_OUTPUTS=1 \
    WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDER_DRM_DEVICE=/dev/dri/renderD128 wayfire -c "$SRC/wayfire-headless.ini" >"$SRC/wayfire.log" 2>&1 &
pids+=($!)
for _ in $(seq 50); do
    sock=$(grep -oP 'Using socket name \K\S+' "$SRC/wayfire.log" 2>/dev/null || true)
    [[ -n $sock ]] && break
    sleep 0.1
done
[[ -n ${sock:-} ]] || { echo "demo-take: wayfire did not start, see $SRC/wayfire.log" >&2; exit 1; }
export WAYLAND_DISPLAY=$sock
sleep 0.5
wlr-randr --output HEADLESS-1 --custom-mode 1920x1072@60Hz

# kitty with the user's config (font, colours the HUD inherits), minus what would show in a take.
# -yaw 0: the demo path was written for the original first view, facing +Z.
# The game waits for Enter, which the path's first step sends.
rm -f "$SRC/kitty.sock"
kitty -o allow_remote_control=socket-only --listen-on "unix:$SRC/kitty.sock" \
    -o window_padding_width=0 -o remember_window_size=no -o cursor_trail=0 \
    -o font_size="${FONT_SIZE:-10}" -o "modify_font=cell_height ${CELL_HEIGHT:--2px}" \
    --start-as=fullscreen sh -c "printf '\033[?25l'; read _; exec '$SRC/cellar' -yaw 0" \
    >"$SRC/kitty.log" 2>&1 &
pids+=($!)
for _ in $(seq 50); do [[ -S $SRC/kitty.sock ]] && break; sleep 0.1; done
sleep 1

if [[ $mode == record ]]; then
    # Same encoder as kinda-mid's readme-media.sh: h264_vaapi at qp 16 repeats far fewer frames
    # than lossless libx264rgb on this machine.
    wf-recorder -o HEADLESS-1 -r 60 -c h264_vaapi -d /dev/dri/renderD128 \
        -p rc_mode=CQP -p qp=16 -f "$SRC/raw.mkv" >"$SRC/record.log" 2>&1 &
    pids+=($!)
    sleep 1
    python3 scripts/demo-drive.py "$SRC/kitty.sock" "$PATHFILE"
    sleep 0.5
else
    python3 scripts/demo-drive.py "$SRC/kitty.sock" "$PATHFILE" --shots "$SRC/shots"
    echo "shots in $SRC/shots/"
fi
