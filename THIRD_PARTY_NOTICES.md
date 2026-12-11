# Third-party licenses and corresponding source

| Component | License and delivery |
|---|---|
| Original TYROTH sources | Apache-2.0. See LICENSE and NOTICE. Trademark rights are reserved. |
| HaGeZi domain lists | GPL-3.0. The editable preferred form is lists/block-domains.txt. lists/ORIGIN.txt identifies both upstream inputs, their revision and local rules. Keep lists/LICENSE.txt on redistribution. |
| Go, miekg/dns, golang.org/x | BSD-family licenses, copyright and patent notices under licenses/. go.mod and go.sum identify the modules and their checksums. |
| google/btree, gVisor | Apache-2.0. See licenses/github.com/google/btree and licenses/gvisor.dev/gvisor. Retain upstream notices when distributing compiled code. |
| wireguard-go, Go Wintun bindings | MIT, licenses/golang.zx2c4.com. The Windows WireGuard engine, Wintun DLL and Tor binaries are separate products with their own distribution terms. |
| Qt Base, Declarative, SVG | The application QML uses dynamically linked Qt. Each Windows recipient receives the matching Qt Recipient Kit with the runtime, source archives, Qt SPDX records, notices, application link objects and instructions for installing compatible modifications with a personal key. Recipients may debug those modifications. The Open Core UI builds separately with the public Qt SDK. |
| Windows SDK, VC runtime | Build prerequisites, governed by the Microsoft license. The public archive contains project source and links against the user's SDK. |

No GPL list is embedded in proprietary object code. A downstream adaptation incorporating GPL-covered material must preserve its applicable terms. A distribution embedding a GPL-only Qt module needs a separate licensing determination. The Windows distribution also carries the Tor expert bundle, Wintun and NSIS notices as applicable. See the vendor licensing guidance. [Apache/GPL compatibility](https://www.apache.org/licenses/GPL-compatibility.html) · [Qt LGPL obligations](https://www.qt.io/development/open-source-lgpl-obligations)
