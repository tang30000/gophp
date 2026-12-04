# Third-Party Notices

GoPHP is distributed under AGPL-3.0-only. The following third-party Go
modules are used at build time; each remains under its own license. Their
full license texts are available in the upstream repositories (and locally
under `$(go env GOMODCACHE)/<module>@<version>/LICENSE`).

| Module | Version | License | Copyright |
|---|---|---|---|
| `filippo.io/edwards25519` | v1.1.0 | BSD-3-Clause | (c) 2009 The Go Authors |
| `github.com/dlclark/regexp2` | v1.11.5 | MIT | (c) Doug Clark |
| `github.com/go-sql-driver/mysql` | v1.9.3 | **MPL-2.0** | (c) The go-sql-driver/mysql Authors |
| `golang.org/x/crypto` | v0.48.0 | BSD-3-Clause | (c) 2009 The Go Authors |
| `golang.org/x/sync` | v0.19.0 | BSD-3-Clause | (c) 2009 The Go Authors |
| `golang.org/x/text` | v0.34.0 | BSD-3-Clause | (c) 2009 The Go Authors |

Notes:

- `github.com/go-sql-driver/mysql` is licensed under the **Mozilla Public
  License 2.0**, a file-level copyleft license. It is used unmodified as a
  dependency; the MPL-covered files remain under MPL-2.0 and this does not
  change the AGPL-3.0-only licensing of the rest of GoPHP. MPL-2.0 is
  compatible with GPL/AGPL family licenses.
- The MIT and BSD-3-Clause licenses permit redistribution under an AGPL
  project provided their copyright notices and license texts are retained.
- No PHP or Zend Engine source code is included in this project. PHP is a
  trademark of The PHP Group; GoPHP is not affiliated with The PHP Group.

When distributing a GoPHP binary, include this file together with the full
license texts of the modules listed above and the `LICENSE` / `NOTICE` files
of this project.
