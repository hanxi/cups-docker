#!/usr/bin/env python3
"""Check the actual FPK layout and embedded runtime before publishing."""
import argparse
import json
import os
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

from build import ARCH, PORTS, validate_runtime


def check_config_hook(fpk, work, variant, defaults):
    cmd = work / "cmd"
    cmd.mkdir()
    for name in ("config_init", "service"):
        script = cmd / name
        script.write_bytes(fpk.extractfile(f"cmd/{name}").read())
        script.chmod(0o755)
    (work / "variant").write_text(variant + "\n")
    env = {"PATH": os.defpath, "TRIM_APPDEST": str(work),
           "TRIM_PKGVAR": str(work / "var"), "TRIM_PKGTMP": str(work / "tmp")}
    cases = [(defaults, ""), ({**defaults, "wizard_port": "65536"}, "port must be")]
    if variant == "web":
        socket = {**defaults, "wizard_connection": "socket", "wizard_cups_socket": "/run/cups/cups.sock"}
        cases += [(socket, ""), ({**socket, "wizard_cups_socket": "cups.sock"}, "absolute CUPS socket path")]
    elif variant == "aio":
        cases.append(({**defaults, "wizard_share": "maybe"}, "Select whether to enable LAN printing."))
    for values, error in cases:
        result = subprocess.run([cmd / "config_init"], cwd=cmd, env={**env, **values},
                                capture_output=True, text=True, timeout=10)
        assert result.returncode == (1 if error else 0), (values, result.stderr)
        if error:
            assert error in result.stderr, result.stderr
    assert not (work / "var").exists()
    assert not (work / "tmp").exists()


def check_upgrade_hook(fpk, work, variant, runtime):
    hook = work / "cmd" / "upgrade_callback"
    hook.write_bytes(fpk.extractfile("cmd/upgrade_callback").read())
    hook.chmod(0o755)
    var = work / "var"
    saved = var / ("cups/printers.conf" if variant == "cups" else "database/cups-web.db")
    saved.parent.mkdir(parents=True)
    saved.write_text("existing application data\n")
    env = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "TRIM_APPDEST": str(work), "TRIM_PKGVAR": str(var),
           "TRIM_PKGTMP": str(work / "tmp"), "TRIM_UID": "12345", "TRIM_GID": "12345"}
    bundle = work / "runtime.tar"
    ready = work / "runtime" / ".ready"
    bundle.write_bytes(b"incomplete runtime archive")
    result = subprocess.run([hook], cwd=hook.parent, env=env, capture_output=True, text=True, timeout=120)
    assert result.returncode == 1 and "Failed to prepare the bundled runtime." in result.stderr, result.stderr
    assert not ready.parent.exists() and not any(path.is_dir() for path in work.glob("runtime.*"))
    runtime.replace(bundle)
    subprocess.run([hook], cwd=hook.parent, env=env, check=True, timeout=120)
    assert ready.is_file() and (ready.parent / "opt/fnos/service").is_file()
    assert saved.read_text() == "existing application data\n"


def check(path, variant, arch, version, check_upgrade=False):
    with tarfile.open(path) as fpk:
        fields = {key.strip(): value.strip() for key, value in (
            line.split("=", 1) for line in fpk.extractfile("manifest").read().decode().splitlines() if "=" in line
        )}
        assert fields["appname"] == f"cups-web-{variant}"
        assert fields["platform"] == ARCH[arch][0]
        assert fields["version"] == version
        for name in ("main", "service", "install_init", "install_callback", "config_init",
                     "config_callback", "upgrade_init", "upgrade_callback", "uninstall_init", "uninstall_callback"):
            assert fpk.getmember(f"cmd/{name}").mode & 0o111
        install = json.load(fpk.extractfile("wizard/install"))
        items = {item["field"]: item for step in install for item in step["items"]}
        assert items["wizard_port"]["initValue"] == PORTS[variant]
        assert fields["service_port"] == "${wizard_port}"
        if variant == "web":
            assert items["wizard_password"]["type"] == "password"
            assert not items["wizard_password"].get("initValue")
            assert {"wizard_connection", "wizard_cups_host", "wizard_cups_socket"} <= items.keys()
            assert items["wizard_cups_host"]["initValue"] == f"localhost:{PORTS['cups']}"
            assert "wizard_share" not in items
        elif variant == "aio":
            assert items["wizard_password"]["type"] == "password"
            assert not items["wizard_password"].get("initValue")
            assert set(items) == {"wizard_port", "wizard_password", "wizard_share"}
            assert items["wizard_share"]["initValue"] == "false"
            assert fields.get("desktop_applaunchname")
        else:
            assert set(items) == {"wizard_port", "wizard_share"}
            assert items["wizard_share"]["initValue"] == "false"
            assert not fields.get("desktop_applaunchname")
        with tempfile.TemporaryDirectory(prefix="fnos-smoke-") as work:
            work = Path(work)
            config = json.load(fpk.extractfile("wizard/config"))
            defaults = {item["field"]: item["initValue"] for step in config for item in step["items"]
                        if "initValue" in item}
            check_config_hook(fpk, work, variant, defaults)
            runtime = work / "runtime.tar.gz"
            cups_files = {"usb-access.py", "cups-files.conf", "cupsd.conf", "cups-sharing.conf"}
            with tarfile.open(fileobj=fpk.extractfile("app.tgz"), mode="r|gz") as app:
                found = set()
                for member in app:
                    found.add(member.name)
                    if member.name == "ui/config":
                        ui = json.load(app.extractfile(member))
                        entry = ui[".url"][fields["desktop_applaunchname"]]
                        assert entry["port"] == fields["service_port"] == "${wizard_port}"
                    if member.name == "runtime.tar":
                        with runtime.open("wb") as out:
                            shutil.copyfileobj(app.extractfile(member), out, 1024 * 1024)
                    if member.name == "variant":
                        assert app.extractfile(member).read().decode().strip() == variant
                    if check_upgrade and member.name in cups_files | {"inside"}:
                        target = work / member.name
                        target.write_bytes(app.extractfile(member).read())
                        target.chmod(member.mode & 0o777)
                assert {"variant", "inside", "runtime.tar"} <= found
                if variant in ("web", "aio"):
                    assert {"ui/config", "ui/images/icon_64.png"} <= found
                else:
                    assert not {"ui/config"} & found
                if variant in ("cups", "aio"):
                    assert cups_files <= found
                else:
                    assert not cups_files & found
            validate_runtime(runtime, variant, arch)
            if check_upgrade:
                check_upgrade_hook(fpk, work, variant, runtime)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    parser.add_argument("--variant", choices=PORTS, required=True)
    parser.add_argument("--arch", choices=ARCH, required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--check-upgrade", action="store_true", help="exercise extraction and chroot using the packaged upgrade hook")
    args = parser.parse_args()
    if args.check_upgrade and os.geteuid() != 0:
        parser.error("--check-upgrade requires root to apply runtime ownership and chroot")
    check(args.package, args.variant, args.arch, args.version, args.check_upgrade)
