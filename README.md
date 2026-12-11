# TYROTH VPN Windows Open Core

Bu arşiv üretim istemcisiyle aynı Git revizyonundan seçilen yedi modülü içerir. `SOURCE-COMMIT.txt` revizyonu gösterir. Uygulama kaynakları için Apache-2.0, alan adı verisi ve bağımlılıklar için ilgili bileşenin lisansı geçerlidir.

| Modül | Arşivdeki uygulama |
|---|---|
| Temel VPN | Windows SCM aracılığıyla sabit WireGuard tünelini sorgulama, başlatma ve durdurma. Profil doğrulaması dağıtımın güvenilir parametrelerini alır. WireGuard for Windows ayrı kurulan veri düzlemidir. |
| Qt arayüzü | Üretimde kullanılan QML, görseller ve TR/EN bileşenleri. Bağımsız Qt hedefi sentetik denetleyiciyle arayüzü sınar. |
| Secure DNS | DoH/DoT, Windows tünel durumuna göre soket bağlama ve rota değişiminde önbellek geçersizleştirme. |
| Standart AdShield | İzin ve engelleme listeleri ile CNAME yanıt denetimi. GPL alan adı listesi dışarıdan okunan düzenlenebilir dosyadır. |
| Kill Switch | Gerçek IPv4/IPv6 WFP kural üretimi, önyükleme kuralları, işlem ve geri alma ilkelleri. Üretim uç noktasını güvenilir ana uygulama sağlar. |
| Auto Reconnect | Tünel amacı, durum geçişi, sınırlı geri çekilme ve el sıkışma denetimleri. |
| Onion Privacy | Doğrulanmış Tor işlemi, devre ve rota yaşam döngüsü, SOCKS, TUN paket köprüsü ve sentetik DNS. Ana uygulama imzası doğrulanmış envanter, kilitli rota ve VPN'e bağlı soket sağlar. |

### Build and test

Use Go 1.26+ with the pinned go.sum, CMake 3.24+, C++20 and Qt 6.12.1 MSVC x64. From an extracted copy:

```powershell
go build -mod=readonly ./...
go test -mod=readonly ./...
cmake -S recovery -B recovery-build -A x64
cmake --build recovery-build --config Release
ctest --test-dir recovery-build -C Release --output-on-failure
cmake -S ui -B ui-build -A x64 "-DCMAKE_PREFIX_PATH=$QtSdk"
cmake --build ui-build --config Release
& "$QtSdk/bin/windeployqt.exe" --release --qmldir apps/windows/ui ui-build/Release/tyroth_ui_preview.exe
ctest --test-dir ui-build -C Release --output-on-failure
```

Use a matching MSVC runtime and the Qt SDK's platform plugins. The UI exercise runs offscreen. The Windows adapter test constructs filters in memory. The Go tests use synthetic traffic. No tests need an installed TYROTH account or an active VPN.

Production authorization, Shield, DPI Bypass, performance and tray controller, Smart Reactivation, TPM and server implementations belong to the private host. The public library accepts authenticated runtime state from its caller. The source package supplies neither a production account provider nor a privileged installer. The Windows kernel data plane belongs to WireGuard for Windows, installed separately. The public SCM adapter fixes the local service name and accepts only query, start or stop rights. Keep Windows ACLs, entitlement and runtime checks at the trusted host boundary.

Third-party notices and corresponding source information are in THIRD_PARTY_NOTICES.md. The public archive is staged locally; no repository or website publication is part of this build.

Qt ile kişisel kurulum için ayrı Qt Recipient Kit, üretim arayüzünün bağlantı nesnelerini, Qt kaynaklarını ve yerel yeniden bağlama araçlarını sağlar. Open Core önizlemesi sentetik denetleyicisiyle bağımsız derlenir.
