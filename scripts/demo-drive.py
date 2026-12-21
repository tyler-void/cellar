#!/usr/bin/env python3
"""Play a scripted path through cellar by sending keys to the kitty that runs it.

    demo-drive.py SOCKET PATHFILE [--shots DIR]

SOCKET is the unix socket kitty listens on (kitty --listen-on unix:SOCKET with
allow_remote_control=socket-only). PATHFILE is a timeline, one step per line,
times in seconds from the start:

    0.0   tap   enter            one key press (kitty key names: w, space, left, f, 1 ...)
    1.0   hold  w 2.5            press w repeatedly for 2.5 s at 45 Hz
    3.0   hold  right 0.4 30     ... at an explicit rate
    3.5   shot  dig              grim screenshot to DIR/dig.png (needs --shots)
    9.0   end                    stop here

The game ticks at 30 Hz and reads every key event as one intent. Movement keys
(w a s d space c) are sent faster than the tick (45 Hz) so no tick goes without
one: a tick with none halves the walking speed. Arrow keys turn 0.08 rad per
event, so they are sent at the tick rate (30 Hz): faster would turn twice in
some ticks.
"""
import json
import os
import socket
import subprocess
import sys
import time

MOVE_HZ = 45.0
LOOK_HZ = 30.0
LOOK_KEYS = {"left", "right", "up", "down"}


def send_key(sock_path, key):
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.connect(sock_path)
    msg = {"cmd": "send-key", "version": [0, 30, 0], "no_response": True,
           "payload": {"keys": [key]}}
    s.sendall(b"\x1bP@kitty-cmd" + json.dumps(msg).encode() + b"\x1b\\")
    s.close()


def parse(path):
    events = []  # (time, kind, arg)
    for n, raw in enumerate(open(path), 1):
        line = raw.split("#", 1)[0].split()
        if not line:
            continue
        t, kind, rest = float(line[0]), line[1], line[2:]
        if kind == "tap":
            events.append((t, "key", rest[0]))
        elif kind == "hold":
            key, dur = rest[0], float(rest[1])
            hz = float(rest[2]) if len(rest) > 2 else (LOOK_HZ if key in LOOK_KEYS else MOVE_HZ)
            k = 0
            while k / hz < dur:
                events.append((t + k / hz, "key", key))
                k += 1
        elif kind in ("shot", "end"):
            events.append((t, kind, rest[0] if rest else ""))
        else:
            sys.exit(f"{path}:{n}: unknown step {kind!r}")
    events.sort(key=lambda e: e[0])
    return events


def main():
    args = sys.argv[1:]
    shots = None
    if "--shots" in args:
        i = args.index("--shots")
        shots = args[i + 1]
        del args[i:i + 2]
        os.makedirs(shots, exist_ok=True)
    sock_path, path = args
    events = parse(path)
    t0 = time.monotonic()
    for t, kind, arg in events:
        delay = t0 + t - time.monotonic()
        if delay > 0:
            time.sleep(delay)
        if kind == "key":
            send_key(sock_path, arg)
        elif kind == "shot" and shots:
            subprocess.run(["grim", os.path.join(shots, arg + ".png")], check=True)
        elif kind == "end":
            break


if __name__ == "__main__":
    main()
