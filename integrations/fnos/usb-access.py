#!/usr/bin/python3
"""Grant the application UID access to supported USB scanners as they appear."""
import glob
import os
import pwd
import re
import signal
import subprocess
import time
from pathlib import Path

UID = pwd.getpwnam("cups-web").pw_uid
DEVICES = Path("/sys/bus/usb/devices")
PAIR = re.compile(r"usb:v([0-9a-f]{4})p([0-9a-f]{4})", re.I)


def text(path):
    try:
        return path.read_text().strip()
    except OSError:
        return ""


def supported_pairs():
    files = glob.glob("/usr/lib/udev/hwdb.d/*sane*.hwdb")
    return {(v.lower(), p.lower()) for path in files for v, p in PAIR.findall(text(Path(path)))}


def access(node, *args):
    return subprocess.run([*args, "--", node], capture_output=True, text=True, check=False)


def grant(node):
    acl = access(node, "getfacl", "-cpn")
    if acl.returncode or re.search(rf"^user:{UID}:", acl.stdout, re.M):
        return False
    # Keep existing group and named-user effective permissions intact.
    mask = re.search(r"^(?:mask|group):[^:]*:([rwx-]{3})", acl.stdout, re.M)
    perms = next((line.split(":")[2].split()[0] for line in acl.stdout.splitlines()
                  if line.startswith("mask::")), mask[1] if mask else "---")
    if "r" not in perms or "w" not in perms:
        # A USB node normally has no existing extended ACL. If it does, do
        # not widen its mask and accidentally grant access to other users.
        if "mask::" in acl.stdout:
            return False
        result = access(node, "setfacl", "-m", f"u:{UID}:rw")
    else:
        result = access(node, "setfacl", "-n", "-m", f"u:{UID}:rw")
    return result.returncode == 0


def stop(*_):
    raise SystemExit


def candidates(pairs):
    for device in DEVICES.iterdir():
        vendor = text(device / "idVendor").lower()
        product = text(device / "idProduct").lower()
        interfaces = list(DEVICES.glob(f"{device.name}:*")) if vendor == "03f0" else []
        hp = any(text(i / "bInterfaceClass") + text(i / "bInterfaceSubClass") == "0701" or
                 text(i / "bInterfaceClass") + text(i / "bInterfaceSubClass") +
                 text(i / "bInterfaceProtocol") == "ffcc00" for i in interfaces)
        if (vendor, product) in pairs or hp:
            bus, dev = text(device / "busnum"), text(device / "devnum")
            if bus.isdecimal() and dev.isdecimal():
                yield Path(f"/dev/bus/usb/{int(bus):03d}/{int(dev):03d}")


def main():
    pairs = supported_pairs()
    added = {}
    signal.signal(signal.SIGTERM, stop)
    try:
        while True:
            for node in candidates(pairs):
                try:
                    inode = node.stat().st_ino
                except OSError:
                    continue
                if added.get(node) != inode and grant(node):
                    added[node] = inode
            time.sleep(2)
    finally:
        for node, inode in added.items():
            try:
                if node.stat().st_ino == inode:
                    access(node, "setfacl", "-n", "-x", f"u:{UID}")
            except OSError:
                continue


if __name__ == "__main__":
    main()
