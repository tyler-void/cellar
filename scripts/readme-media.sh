#!/usr/bin/env bash
# The README's media from a take recorded by scripts/demo-take.sh: an H.264 video uploaded to
# GitHub as an attachment (a video in the repo does not render as a player) and a still. Neither
# is committed by this script. Adapted from kinda-mid's scripts/readme-media.sh.
#
#   scripts/readme-media.sh check           size, duration, and the game's frame cadence
#   scripts/readme-media.sh sheet [A] [B]   media-src/sheet.png: a frame per second from A to B s
#   scripts/readme-media.sh still T         media-src/cellar.png: the frame at T s, full size
#   scripts/readme-media.sh video           media-src/cellar.mp4: 60 fps, full width, CRF
#
# Environment:
#   START     video: first second of the take to use (default: where the game first appears).
#   LEN       video: seconds to use (default: to 0.4 s after the last change).
#   CRF       video: x264 quality (default 16). The blocks compress well; check the size it prints.
set -euo pipefail

cd "$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
SRC=${SRC:-media-src}
RAW=${RAW:-$SRC/raw.mkv}
ATTACHMENT_LIMIT=10000000 # GitHub's free-plan video attachment cap, 10 MB.

die() { echo "readme-media: $*" >&2; exit 1; }
[[ -f $RAW ]] || die "no $RAW yet: run scripts/demo-take.sh record first"
size() { stat -c %s "$1"; }
human() { numfmt --to=si --suffix=B "$1"; }
probe() { ffprobe -v error -select_streams v:0 -show_entries "stream=$1" -of csv=p=0 "$RAW"; }
duration() { ffprobe -v error -show_entries format=duration -of csv=p=0 "$RAW"; }

# Mean luma difference to the previous frame, one line per frame of the 60 fps take.
diffs() {
    [[ $SRC/diff.txt -nt $RAW ]] ||
        ffmpeg -v error -i "$RAW" -vf "scale=480:-2,format=gray,tblend=all_mode=difference,signalstats,metadata=print:key=lavfi.signalstats.YAVG:file=-" -f null - |
        awk -F= '/YAVG/ { print $2 }' >"$SRC/diff.txt"
    cat "$SRC/diff.txt"
}
first_change() { diffs | awk '$1 > 1 { printf "%.3f", NR / 60; exit }'; }
last_change() { diffs | awk '$1 > 0.05 { l = NR } END { printf "%.3f", l / 60 }'; }

# RGB to 4:2:0 with BT.709 matrix and tags, so browsers and players show the game's colours. The
# half-block pixels are 8x8 and start on even coordinates, so 4:2:0 chroma never straddles two.
BT709=(-colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv)

cmd=${1:-}
shift || true
case $cmd in
check)
    echo "size:     $(probe width)x$(probe height), $(probe codec_name), $(probe r_frame_rate) fps, $(duration)s"
    echo "game:     appears at $(first_change)s, last change at $(last_change)s"
    # The game draws at 30 Hz into a 60 fps capture: while anything moves, the picture changes
    # every 2 frames. A 1 next to a 3 is the 30 Hz tick slipping against the 60 Hz output (one
    # 16 ms wobble); a lone 4 inside a camera pan is a tick without its key (a stall or a double
    # turn); long gaps are the path's pauses.
    diffs | awk '{ if ($1 > 0.05) { if (last) hist[NR - last]++; last = NR } } END {
        for (g = 1; g <= 6; g++) printf "gap %d:    %d\n", g, hist[g]
        n = hist[1] + hist[2] + hist[3]
        if (n) printf "cadence:  %.1f%% of changes 2 frames apart\n", 100 * hist[2] / n
    }'
    ;;
sheet)
    from=${1:-$(first_change)} to=${2:-$(duration)}
    ffmpeg -y -v error -ss "$from" -to "$to" -i "$RAW" \
        -vf "fps=1,scale=480:-2,drawtext=text='%{pts\:hms\:$from}':x=8:y=8:fontsize=20:fontcolor=white:box=1:boxcolor=black@0.6,tile=4x6" \
        -frames:v 1 "$SRC/sheet.png"
    echo "$SRC/sheet.png"
    ;;
still)
    at=${1:?usage: $0 still SECONDS}
    out=$SRC/cellar.png
    ffmpeg -y -v error -ss "$at" -i "$RAW" -frames:v 1 -update 1 \
        -vf "scale=out_range=full,format=rgb24" -compression_level 9 "$out"
    echo "$out: $(probe width)x$(probe height), $(human "$(size "$out")")"
    ;;
video)
    out=$SRC/cellar.mp4
    start=${START:-$(first_change)}
    len=${LEN:-$(awk -v s="$start" -v l="$(last_change)" 'BEGIN { printf "%.3f", l + 0.4 - s }')}
    # 60 fps and full width: the game's 30 Hz frames land on the capture's 60 Hz grid with the odd
    # slip, which 30 fps would turn into a dropped frame; any scaling blurs the 8 px blocks.
    ffmpeg -y -v error -ss "$start" -t "$len" -i "$RAW" -an \
        -vf "scale=in_range=full:out_range=tv:out_color_matrix=bt709,format=yuv420p" \
        -c:v libx264 -preset slow -tune animation -crf "${CRF:-16}" "${BT709[@]}" \
        -movflags +faststart "$out"
    bytes=$(size "$out")
    echo "$out: ${len}s from ${start}s, $(human "$bytes") (limit $(human $ATTACHMENT_LIMIT))"
    ((bytes < ATTACHMENT_LIMIT)) || die "over the limit: raise CRF or lower LEN"
    ;;
*)
    sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'
    [[ -z $cmd ]] || exit 2
    ;;
esac
