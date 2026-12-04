GoPHP 0.5.0 - binary distribution
PHP compatibility target: 7.4.33
License: AGPL-3.0-only (see LICENSE, NOTICE, THIRD-PARTY-NOTICES.md, licenses/)

Binaries (pick the one matching your OS and CPU):
  gophp-windows-amd64.exe   Windows / x86-64
  gophp-windows-arm64.exe   Windows / ARM64
  gophp-linux-amd64         Linux  / x86-64
  gophp-linux-arm64         Linux  / ARM64

Also included:
  LICENSE                   GNU Affero General Public License v3
  NOTICE                    Copyright, alternative licensing, trademarks
  THIRD-PARTY-NOTICES.md    Dependency license summary
  licenses/                 Full texts of bundled Go module licenses
  SHA256SUMS.txt            SHA-256 checksums

Windows (x86-64 shown; use the arm64 .exe on ARM64 Windows):
  gophp-windows-amd64.exe version
  gophp-windows-amd64.exe script.php
  gophp-windows-amd64.exe -S localhost:8080
  (document root: ./www relative to the current directory)

Linux (x86-64 shown; use gophp-linux-arm64 on ARM64):
  chmod +x gophp-linux-amd64
  ./gophp-linux-amd64 version
  ./gophp-linux-amd64 script.php
  ./gophp-linux-amd64 -S localhost:8080

All builds are static (CGO_ENABLED=0) and built with -trimpath.

Verify: sha256sum -c SHA256SUMS.txt        (Linux)
         Get-FileHash -Algorithm SHA256    (PowerShell)

Source: https://github.com/tang30000/gophp
