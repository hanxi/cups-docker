#!/bin/bash
set -eu

apt-get update
apt-get install -y --no-install-recommends \
    libreoffice-core libreoffice-writer libreoffice-calc libreoffice-impress \
    openjdk-21-jre ghostscript
apt-get clean
rm -rf /var/lib/apt/lists/*

# Headless LibreOffice needs a writable profile even when HOME is explicit.
mkdir -p /root/.cache/dconf /root/.config/libreoffice /root/.local/share/libreoffice
chmod 700 /root/.cache/dconf
