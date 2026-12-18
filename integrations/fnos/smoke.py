#!/usr/bin/env python3
"""Check the actual FPK layout and embedded runtime before publishing."""
import argparse
import json
import shutil
import tarfile
import tempfile
from pathlib import Path

from build import ARCH, validate_runtime


def check(path, variant, arch, version):
    with tarfile.open(path) as fpk:
        fields = {key.strip(): value.strip() for key, value in (
            line.split("=", 1) for line in fpk.extractfile("manifest").read().decode().splitlines() if "=" in line
        )}
        assert fields["appname"] == f"cups-web-{variant}"
        assert fields["platform"] == ARCH[arch][0]
        assert fields["version"] == version
        for name in ["main", "install_callback", "upgrade_callback", "config_callback", "uninstall_init"]:
            assert fpk.getmember(f"cmd/{name}").mode & 0o111
        install = json.load(fpk.extractfile("wizard/install"))
        items = {item["field"]: item for step in install for item in step["items"]}
        assert items["wizard_password"]["type"] == "password"
        assert not items["wizard_password"].get("initValue")
        assert ("wizard_share" in items) == (variant == "aio")
        with tempfile.TemporaryDirectory(prefix="fnos-smoke-") as work:
            runtime = Path(work) / "runtime.tar.gz"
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
                assert {"variant", "inside", "ui/config", "ui/images/icon_64.png", "runtime.tar"} <= found
            validate_runtime(runtime, variant, arch)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    parser.add_argument("--variant", choices=["aio", "web"], required=True)
    parser.add_argument("--arch", choices=ARCH, required=True)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    check(args.package, args.variant, args.arch, args.version)
