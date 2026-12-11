import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Controls.Material

ApplicationWindow {
    id: root
    visible: false
    width: Math.min(660, Screen.desktopAvailableWidth); height: Math.min(740, Screen.desktopAvailableHeight - 44)
    minimumWidth: Math.min(420, Screen.desktopAvailableWidth); minimumHeight: Math.min(550, Screen.desktopAvailableHeight - 44)
    title: "TYROTH VPN   V1.4.1"
    readonly property bool wide: width >= 1100
    readonly property bool labAvailable: typeof identityLab !== "undefined" && identityLab !== null
    color: "#0B1319"
    Material.theme: Material.Dark
    Material.accent: mint
    Material.primary: "#145c50"
    Material.background: "#122029"
    Material.foreground: "#edf5f4"
    component ThemedDialog: Dialog {
        background: Rectangle {radius:16;color:"#122029";border.color:"#31484d"}
        Overlay.modal: Rectangle {color:"#aa040b10"}
    }
    component LazyDialog: Loader {
        id: host
        active: false
        property int selectedPage: 0
        // Loader creation may finish after the open request. Open on loaded,
        // or reopen the already-created popup without reconstructing it.
        function open() {
            if (active) {
                if (item) item.open()
            } else {
                active = true
            }
        }
        onLoaded: if (item) item.open()
        Connections {
            target: host.item
            function onClosed() {
                const closedPopup = host.item
                Qt.callLater(function() {
                    if (host.item && host.item === closedPopup && !host.item.visible)
                        host.active = false
                })
            }
        }
    }
    component Actions: DialogButtonBox {
        property bool confirm: false
        BoundedButton { text: root.tr2("İptal","Cancel"); visible: box.confirm; DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
        BoundedButton { objectName:"dialogAcceptButton"; text: box.confirm ? root.tr2("Tamam","OK") : root.tr2("Kapat","Close"); DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole }
        id: box
    }
    readonly property color mint: "#65E6B3"
    readonly property color dim: "#91A9B0"
    function updateStatusText(state, version) {
        switch (state) {
        case "current": return tr2("Uygulama güncel","Up to date")
        case "feed_missing": return tr2("Güncelleme bilgisi sunucuda bulunamadı (404).","Update information is missing on the server (404).")
        case "signature_missing": return tr2("Güncelleme imzası sunucuda bulunamadı (404).","Update signature is missing on the server (404).")
        case "request_error": return tr2("Güncelleme sunucusundan geçerli yanıt alınamadı.","Could not obtain a valid response from the update server.")
        case "verification_error": return tr2("Güncelleme bilgisi veya imzası geçersiz. Kurulum başlatılmadı.","Update information or signature is invalid. Setup was not launched.")
        case "error": return tr2("Güncelleme işlemi başarısız. Kurulum başlatılmadı.","Update operation failed. Setup was not launched.")
        case "checking": return tr2("Güncellemeler denetleniyor…","Checking for updates…")
        case "available": return tr2("Yeni sürüm: ","New version: ")+version
        case "downloading": return tr2("Kurulum indiriliyor…","Downloading installer…")
        case "verifying_installer": return tr2("Kurulum dosyası doğrulanıyor…","Verifying the installer…")
        case "downloaded": return tr2("İndirildi, kurulum onayını bekliyor","Downloaded, awaiting install approval")
        default: return ""
        }
    }
    function dpiReason() {
        if (d.dpiConflict) return tr2("Mevcut proxy veya otomatik yapılandırma korunuyor.","Existing proxy or automatic configuration preserved.")
        if (d.dpiError) return tr2("Windows proxy ayarı uygulanamadı.","Windows proxy setting could not be applied.")
        return tr2("Bağlantı koruması doğrulanamadı","Connection protection unverified")
    }
    function toolStatus(bit) {
        const selected=!!((d.desiredTools||0)&bit)
        if(!((d.toolMode||0)&bit)){
            if(selected && d.networkStarting) return tr2("Başlatılıyor","Starting")
            return selected ? tr2("Hizmet doğrulanamadı","Service unverified") : tr2("Kapalı","Off")
        }
        if(bit===4){
            if(d.dpiError || d.dpiConflict) return dpiReason()
            return d.dpiAttached ? tr2("Etkin","Active") : tr2("Doğrulanamadı","Unverified")
        }
        if(d.dnsHealthy) return tr2("Etkin ve doğrulandı","Active and verified")
        if(d.dnsChecking) return tr2("DNS yolu doğrulanıyor…","Verifying DNS path…")
        return tr2("Etkin ancak DNS yolu doğrulanamadı","Active, DNS path unverified")
    }
    function guardText() {
        if (d.inspecting) return tr2("Denetleniyor…","Checking…")
        switch (d.guardState) {
        case 1: return tr2("Kapalı","Off")
        case 2: return tr2("Etkin","Active")+" · "+d.guardRules+"/11"
        case 3: return tr2("Eksik","Incomplete")+" · "+d.guardRules+"/11"
        case 4: return tr2("Hatalı yapılandırma","Invalid configuration")
        default: return tr2("Doğrulanamadı","Unverified")+(d.guardState===0 && d.guardError?" · "+d.guardError:"")
        }
    }
    property Item dpiControl: null
    property var d: vpn.data
    readonly property bool en: !!d.english
    readonly property bool live: d.state === "connected"
    function describeState(state) {
        const labels = {
            connected:tr2("Bağlandı","Connected"), stopped:tr2("Bağlantı kapalı","Disconnected"),
            offline:tr2("Ağ bağlantısı yok","Network unavailable"), recovering:tr2("Yeniden bağlanılıyor","Reconnecting"),
            connecting:tr2("Bağlanılıyor","Connecting"), unreachable:tr2("Sunucuya ulaşılamıyor","Server unreachable"),
            transition:tr2("Durum değişiyor","Changing state"), error:tr2("Hizmet durumu okunamadı","Service status unavailable")
        }
        return labels[state] || tr2("Durum bilinmiyor","Unknown state")
    }
    function tr2(t,e) { return en ? e : t }
    readonly property string updateNotes: typeof updates === "undefined" ? "" : (en ? updates.notesEn : updates.notesTr) || ""
    function bytes(n) {
        if (n === undefined) return "—"
        let i = 0; let v = Number(n); let u = ["B","KiB","MiB","GiB","TiB"]
        while(v >= 1024 && i < 4){v /= 1024; i++}
        return v.toLocaleString(Qt.locale(en?"en_US":"tr_TR"),"f",i ? 1 : 0) + " " + u[i]
    }
    function duration(t) { return [Math.floor(t/3600), Math.floor(t/60)%60, t%60].map(x=>("0"+x).slice(-2)).join(":") }
    component Caption: Label { color: root.dim; font.pixelSize: 12; font.letterSpacing: 0.7 }
    component Panel: Rectangle { clip: true; color: "#121F28"; radius: 18; border.color: "#293B43" }
    component Datum: ColumnLayout {
        property alias caption: cap.text
        property alias value: val.text
        spacing: 3
        Caption { id: cap }
        Label { id: val; color: "#f4faf8"; font.pixelSize: 17; font.weight: Font.DemiBold }
    }
    LazyDialog {
        id:activationPage
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup0; title:root.tr2("Cihaz aktivasyonu","Device activation")
        modal:true;anchors.centerIn:parent;width:Math.min(root.width-16,480);height:Math.min(root.height-16,600)
        footer: Actions {}
        contentItem:Activation {
            d:root.d; en:root.en; labMode:root.labAvailable
            accountAvailable: typeof vpn.accountState !== "undefined"
            onLabRequested:{popup0.close();labPage.open()}
            onAccountRequested:{popup0.close();accountPage.open()}
        }
        Connections {target:vpn;function onChanged(){if(root.d.activated)popup0.close()}}
    }
    }
    LazyDialog {
        id: labPage
        sourceComponent: ThemedDialog {
            id: labDialog
            parent: root.contentItem
            anchors.centerIn: parent
            modal: true
            closePolicy: Popup.NoAutoClose
            width: Math.min(root.width-16,500)
            height: Math.min(root.height-16,680)
            title: root.tr2("Anonim hesap (test)","Anonymous account (lab)")
            contentItem: IdentityLab { controller: identityLab; en: root.en }
            footer: DialogButtonBox {
                BoundedButton { text: root.tr2("Kapat","Close"); enabled: !identityLab.state.busy; onClicked: labDialog.close() }
            }
            onClosed: identityLab.closeSession()
        }
    }
    LazyDialog {
        id:accountPage
        objectName: "accountLoader"
        sourceComponent: ThemedDialog {
            id: accountDialog
            objectName: "accountDialog"
            parent: root.contentItem
            anchors.centerIn: parent
            modal: true
            width: Math.min(root.width-24,600)
            padding: 20
            spacing: 8
            height: Math.min(root.height-24,accountBody.contentHeight+
                header.implicitHeight+footer.implicitHeight+topPadding+bottomPadding+2*spacing)
            title: root.tr2("Anonim hesap","Anonymous account")
            background: Rectangle {radius:16;color:"#121F28";border.color:"#293B43"}
            header: Label {
                objectName: "accountTitle"
                text: accountDialog.title
                font.pixelSize:26
                font.weight:Font.DemiBold
                color:"#edf5f4"
                leftPadding:accountDialog.leftPadding
                rightPadding:accountDialog.rightPadding
                topPadding:18
                bottomPadding:4
                wrapMode:Text.Wrap
            }
            contentItem: Account { id: accountBody; controller: vpn; en: root.en }
            footer: Actions {}
            onOpened: vpn.openAccount()
            onClosed: vpn.closeAccount()
        }
    }
    property var navLabels: [tr2("Ana Ekran","Home"), tr2("Güvenlik Merkezi","Security Center"),
        tr2("Trafik İstatistikleri","Traffic Statistics"), tr2("Bağlantı Durumu","Connection Status"),
        tr2("Hesap & Abonelik","Account & Subscription"), tr2("Ayarlar","Settings"), tr2("Hakkında","About")]
    readonly property var navIcons: ["shield","verified","chart","clock","user-round","settings","info"]
    function navigate(index) {
        if (index === 0) dashboard.contentItem.contentY = 0
        else if (index === 1) security.open()
        else if (index === 5) settings.open()
        else { details.selectedPage = index; details.open() }
    }
    LazyDialog {
        id:details
        objectName: "detailsLoader"
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup1
        readonly property int page: details.selectedPage
        anchors.centerIn: parent
        width: Math.min(460, root.width-32)
        modal: true
        title: root.navLabels[page]
        footer: Actions {}
        ColumnLayout {
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: {
                if (popup1.page === 2) return root.tr2("Bugün","Today")+"   "+root.bytes(root.d.daily)+"\n"+root.tr2("Bu ay","This month")+"   "+root.bytes(root.d.monthly)
                if (popup1.page === 3) return root.describeState(root.d.state || "")
                if (popup1.page === 4) return root.d.activated ? root.tr2("Cihaz etkinleştirildi","Device activated") : root.tr2("Aktivasyon bekleniyor","Awaiting activation")
                return "TYROTH VPN   V1.4.1"
            }
        }
        BoundedButton {
            Layout.fillWidth: true
            visible: root.labAvailable && popup1.page===4
            text:root.tr2("Anonim hesap (test)","Anonymous account (lab)")
            onClicked:{popup1.close();labPage.open()}
        }
        BoundedButton {
            objectName: "accountEntry"
            Layout.fillWidth: true
            visible: !root.labAvailable && popup1.page===4 && typeof vpn.accountState !== "undefined"
            text:root.tr2("Anonim hesap","Anonymous account")
            onClicked:{popup1.close();accountPage.open()}
        }
        Panel {
                Layout.fillWidth: true;  implicitHeight: 184; visible: popup1.page===2
                ColumnLayout {anchors.fill: parent;anchors.margins: 15;spacing: 8
                    Label {text:root.tr2("Canlı Trafik","Live Traffic");font.bold:true}
                    RowLayout { Layout.fillWidth: true
                        Datum {Layout.fillWidth:true;caption:"↓  "+root.tr2("İNDİRME","DOWNLOAD");value:root.bytes(root.d.rx)+"/s"}
                        Datum {Layout.fillWidth:true;caption:"↑  "+root.tr2("YÜKLEME","UPLOAD");value:root.bytes(root.d.tx)+"/s"}
                        Caption {text:"60 s"}
                    }
                    Loader {
                        id: chart
                        objectName: "trafficChartLoader"
                        Layout.fillWidth:true;Layout.fillHeight:true
                        active: popup1.opened && popup1.page===2 && root.visible && root.visibility!==Window.Minimized
                        sourceComponent: Canvas {
                            property var samples: []
                            function sample(rx, tx) {
                                if (samples.length===60) samples.shift()
                                samples.push({rx:rx, tx:tx})
                                requestPaint()
                            }
                            onPaint: {
                                let c=getContext("2d"); c.clearRect(0,0,width,height)
                                let h=samples, peak=1
                                for(let s of h) peak=Math.max(peak,s.rx||0,s.tx||0)
                                for(let frac of [0.25,0.75]) {c.strokeStyle="#253843";c.beginPath();c.moveTo(0,height*frac);c.lineTo(width,height*frac);c.stroke()}
                                for(let k of ["tx","rx"]) {c.strokeStyle=k==="rx"?"#65E6B3":"#7cbcff";c.lineWidth=2;c.beginPath();let pen=false
                                    for(let i=0;i<h.length;i++){let v=h[i][k];if(v===undefined){pen=false;continue}let x=width*(60-h.length+i)/59,y=height-2-(height-4)*v/peak
                                    if(pen)c.lineTo(x,y);else c.moveTo(x,y);pen=true} c.stroke()}
                            }
                        }
                    }

                }
            }

            Timer { interval:1000;repeat:true;running:popup1.opened && popup1.page===2 && root.visible && root.visibility!==Window.Minimized && !!root.d.running
                onTriggered: if (chart.item) chart.item.sample(root.d.rx,root.d.tx)
            }
        }

    }
    }
    ScrollView {
        id: dashboard
        objectName: "dashboardViewport"
        clip: true
        anchors.left:parent.left; anchors.right:parent.right
        anchors.top:parent.top; anchors.bottom:parent.bottom
        contentWidth:availableWidth
        GridLayout {
            width:dashboard.availableWidth
            columns: 1
            columnSpacing:0; rowSpacing:9
            RowLayout {
                Layout.columnSpan:parent.columns
                Layout.fillWidth:true; Layout.leftMargin:22; Layout.rightMargin:22
                Layout.preferredHeight:42
                objectName:"dashboardHeader"
                clip:true
                Image {objectName:"dashboardLogo";source:"qrc:/assets/tyroth.png";sourceSize.width:Math.ceil(30*Screen.devicePixelRatio);sourceSize.height:Math.ceil(30*Screen.devicePixelRatio);Layout.preferredHeight:30;Layout.preferredWidth:30}
                Label {Layout.fillWidth:true;Layout.minimumWidth:0;elide:Text.ElideRight;text:"TYROTH VPN";font.bold:true;font.pixelSize:18}
                BoundedToolButton {objectName:"securityShortcut";text:root.navLabels[1]; icon.source:"qrc:/icons/verified.svg"; icon.width:18; icon.height:18; icon.color:root.mint; display:root.width>=570?AbstractButton.TextBesideIcon:AbstractButton.IconOnly; Accessible.name:root.navLabels[1];onClicked:security.open()}
                BoundedToolButton {objectName:"settingsShortcut";text:root.navLabels[5]; icon.source:"qrc:/icons/settings.svg"; icon.width:18; icon.height:18; icon.color:root.mint; display:root.width>=570?AbstractButton.TextBesideIcon:AbstractButton.IconOnly; Accessible.name:root.navLabels[5];onClicked:settings.open()}
                BoundedToolButton {
                    id: accountShortcut
                    objectName: "accountShortcut"
                    Layout.minimumWidth: 40
                    Layout.minimumHeight: 40
                    text: root.navLabels[4]
                    display: AbstractButton.IconOnly
                    icon.source: "qrc:/icons/user-round.svg"
                    icon.width: 24
                    icon.height: 24
                    icon.color: hovered || visualFocus ? root.mint : root.dim
                    focusPolicy: Qt.StrongFocus
                    Accessible.name: text
                    onClicked: {
                        if (root.labAvailable) labPage.open()
                        else if (typeof vpn.accountState !== "undefined") accountPage.open()
                        else root.navigate(4)
                    }
                }
                BoundedToolButton {
                    id: menuButton
                    objectName:"moreShortcut";text:"⋮";Accessible.name:root.tr2("Menü","Menu");onClicked:more.open()
                    LazyDialog {
                        id:more
                        objectName:"moreLoader"
                        sourceComponent: Menu {
                            parent:menuButton
                            Repeater {model:[2,3,4,6];BoundedMenuItem {required property int modelData;text:root.navLabels[modelData];icon.source:"qrc:/icons/"+root.navIcons[modelData]+".svg";icon.color:root.mint;icon.width:18;icon.height:18;onTriggered:root.navigate(modelData)}}
                        }
                    }
                }
            }
            ColumnLayout {
                Layout.fillWidth:true; Layout.preferredWidth:500; spacing:9
            Panel {
                Layout.fillWidth: true; Layout.leftMargin: 22; Layout.rightMargin: 22; implicitHeight: 220
                color: "#11292E"
                // Static decorative wave: no per-window JavaScript canvas
                // context or repaint work; the live statistics canvas is unchanged.
                Image {
                    anchors.fill:parent
                    source:"qrc:/decor/connection-wave.svg"
                    sourceSize.width: 660
                    sourceSize.height: 220
                    fillMode: Image.Stretch
                    smooth: true
                }
                ColumnLayout {
                    anchors.centerIn: parent; spacing: 5
                    Caption { Layout.alignment: Qt.AlignHCenter; text: "TYROTH SECURE CONNECTION" }
                    AbstractButton {
                        id: power; Layout.alignment: Qt.AlignHCenter; implicitWidth: 110; implicitHeight: implicitWidth
                        clip: true; focusPolicy: Qt.StrongFocus
                        enabled: !root.d.adminBusy && (!root.d.activated || !!root.d.ready)
                        Accessible.name: root.d.running ? root.tr2("Bağlantıyı kes","Disconnect") : root.d.resumeRequested ? root.tr2("İptal","Cancel") : root.tr2("Bağlan","Connect")
                        onClicked: { if(root.d.activated)vpn.toggle();else activationPage.open() }
                        background: Rectangle {
                            radius: width/2; color: power.down?"#204d44":"#102327"; border.color: "#24e69a"; border.width: 5
                            Rectangle { anchors.fill: parent; anchors.margins: 8; radius: width/2; color: "transparent"; border.color: power.visualFocus?"#a4ffda":"#2d544d"; border.width:power.visualFocus?2:1 }
                            scale: power.down ? 0.94 : 1
                            Behavior on scale { NumberAnimation {duration: 160} }
                        }
                        contentItem: Column {
                            anchors.centerIn: parent; topPadding: 15; spacing: 2
                            LineIcon { anchors.horizontalCenter:parent.horizontalCenter; symbol:"power";width:40;height:40 }
                            Label { anchors.horizontalCenter: parent.horizontalCenter; text: power.Accessible.name; color: "#e4fff3"; font.bold: true }
                        }
                    }
                    Label { id:stateLabel; objectName:"connectionStateLabel"; Layout.alignment: Qt.AlignHCenter; font.pixelSize: 19; text: {
                        if(root.d.state==="offline") return root.tr2("Ağ bağlantısı yok","Network unavailable")
                        if(root.d.state==="recovering") return root.tr2("Yeniden bağlanılıyor…","Reconnecting…")
                        if(root.d.state==="unreachable") return root.tr2("Sunucuya ulaşılamıyor","Server unreachable")
                        if(root.d.state==="connecting") return root.tr2("Bağlanılıyor…","Connecting…")
                        if(root.d.state==="error") return root.tr2("Tünel hizmeti okunamadı","Cannot read tunnel service")
                        if(root.d.state==="transition") return root.tr2("Durum değişiyor…","Changing state…")
                        if(root.live) return root.tr2("Bağlandı","Connected")
                        return root.d.running?root.tr2("Bağlantı doğrulanıyor…","Verifying connection…"):root.tr2("Bağlantı kapalı","Disconnected")
                    }}
                    RowLayout { Layout.alignment:Qt.AlignHCenter
                        BoundedToolButton {
                            objectName:"exitIpButton"
                            text: {
                                const label = root.d.onionWanted ? root.tr2("Özel çıkış IP","Private exit IP")
                                    : root.d.running ? root.tr2("VPN çıkış IP","VPN exit IP")
                                    : root.tr2("Genel IP adresim","My public IP")
                                const value = root.d.ipStatus === "verified" ? root.d.external
                                    : root.d.ipStatus === "checking" ? root.tr2("Denetleniyor…","Checking…")
                                    : root.d.ipStatus === "unverified" ? root.tr2("Doğrulanamadı","Unverified")
                                    : root.tr2("Doğrula","Verify")
                                return label + "   " + value
                            }
                            enabled:!root.d.adminBusy && root.d.ipStatus!=="checking"
                                && (!root.d.onionWanted || (root.d.running && root.d.onionPhase===2))
                            onClicked:confirmIp.open()
                        }
                        Caption {text:root.duration(root.d.seconds || 0)}
                    }
                }
            }
            Panel {
                Layout.fillWidth: true; Layout.leftMargin: 22; Layout.rightMargin: 22; implicitHeight: 58
                RowLayout { anchors.fill: parent; anchors.margins: 10; spacing: 10
                    Column { Repeater {model: ["#151515","#d14343","#efbf50"]; Rectangle {required property string modelData; width:28;height:6;color:modelData} } }
                    Datum {caption: root.tr2("SUNUCU","SERVER"); value: root.tr2("Almanya · Frankfurt","Germany · Frankfurt") }
                    Item { Layout.fillWidth: true }
                    Caption {text: root.d.ping === undefined ? "—" : root.d.ping+" ms"}
                    BoundedToolButton { text: root.tr2("Sunucular  ›","Servers  ›"); onClicked: servers.open() }
                }
            }
            }
            ColumnLayout {
                Layout.fillWidth:true; Layout.preferredWidth:410; Layout.alignment:Qt.AlignTop; spacing:8
            Caption {Layout.leftMargin:26;text:root.tr2("TYROTH GÜVENLİK ARAÇLARI","TYROTH SECURITY TOOLS");color:root.mint}
            Repeater {
                id: toolCards
                onItemAdded: (index,item) => { if (index === 2) root.dpiControl = item.toolControl }
                onItemRemoved: (index,item) => { if (index === 2) root.dpiControl = null }
                model: [{"title":"Secure DNS","key":"dns","bit":1,"glyph":"shield"},{"title":"TYROTH AdShield","key":"ads","bit":2,"glyph":"adshield"},{"title":"TYROTH DPI Bypass","key":"dpi","bit":4,"glyph":"network"}]
                Panel {
                    required property var modelData
                    property alias toolControl: feature
                    Layout.fillWidth:true;Layout.leftMargin:22;Layout.rightMargin:22;implicitHeight:58
                    RowLayout {anchors.fill:parent;anchors.leftMargin:16;anchors.rightMargin:16;spacing:12
                        LineIcon {symbol:modelData.glyph;Layout.preferredWidth:22;Layout.preferredHeight:22}
                        ColumnLayout {
                            Layout.fillWidth:true; spacing:3
                            Label {objectName:modelData.key+"ToolTitle";Layout.fillWidth:true;elide:Text.ElideRight;text:modelData.title;font.weight:Font.DemiBold}
                            Label {Layout.fillWidth:true;elide:Text.ElideRight;color:root.dim;font.pixelSize:12
                                text:modelData.key==="dns"?root.tr2("Şifreli DNS (DoH / DoT)","Encrypted DNS (DoH / DoT)"):
                                    modelData.key==="ads"?root.tr2("Yerel reklam, takipçi ve zararlı alan adı filtresi","Local ad, tracker and malicious domain filter"):
                                    root.tr2("Gelişmiş HTTPS bağlantı desteği","Enhanced HTTPS connection support")
                            }
                        }
                        BoundedSwitch { clip:true;
                            id: feature; objectName:modelData.key+"ToolSwitch"; Accessible.name:modelData.title
                            enabled:!root.d.adminBusy && !root.d.onionWanted
                            property bool observed: !!((root.d.toolMode || 0) & modelData.bit)
                            checked:observed
                            onClicked: {
                                checked = Qt.binding(function() { return feature.observed })
                                vpn.networkTool(modelData.key,!((root.d.desiredTools || 0) & modelData.bit))
                            }
                        }
                    }
                }
            }
            // Experimental mode: explicit opt-in, observed service state only.
            Panel {
                Layout.fillWidth:true;Layout.leftMargin:22;Layout.rightMargin:22;implicitHeight:72
                RowLayout {anchors.fill:parent;anchors.leftMargin:16;anchors.rightMargin:16;spacing:12
                    LineIcon {symbol:"lock";Layout.preferredWidth:22;Layout.preferredHeight:22}
                    ColumnLayout {
                        Layout.fillWidth:true;spacing:3
                        Label {Layout.fillWidth:true;elide:Text.ElideRight;text:"TYROTH Onion Privacy";font.weight:Font.DemiBold}
                        Label {Layout.fillWidth:true;elide:Text.ElideRight;color:"#B49AF5";font.pixelSize:12;text:root.tr2("Çok katmanlı gizlilik","Multi-layer privacy")}
                        Label {Layout.fillWidth:true;elide:Text.ElideRight;color:root.dim;font.pixelSize:11
                            text:root.d.onionPhase===2?root.tr2("Özel yönlendirme etkin · deneysel","Private routing active · experimental"):
                                root.d.onionWanted?root.tr2("Trafik kilitli · bağlantı bekleniyor","Traffic locked · waiting for connection"):
                                root.tr2("Deneysel · yalnızca TCP","Experimental · TCP only")}
                    }
                    BoundedSwitch { clip:true;
                        id:onionSwitch;objectName:"onionToolSwitch";Accessible.name:"TYROTH Onion Privacy"
                        enabled:!root.d.adminBusy && (!!root.d.onionWanted || (!!root.d.activated && !!root.d.ready))
                        checked:!!root.d.onionWanted
                        onClicked:{
                             checked=Qt.binding(function(){return !!root.d.onionWanted})
                             if(root.d.onionWanted) vpn.networkTool("onion",false)
                             else if(root.d.running) confirmOnionSwitch.open()
                             else vpn.networkTool("onion",true)
                         }
                    }
                }
            }
            Label {objectName:"dpiPathNotice";Layout.leftMargin:26;Layout.rightMargin:26;Layout.fillWidth:true;wrapMode:Text.Wrap
                visible:!!((root.d.toolMode||0)&4) && (!root.d.dpiAttached || !!root.d.dpiConflict || !!root.d.dpiError)
                color:"#ffbd98";text:root.dpiReason()}
            Label {objectName:"dnsPathNotice";Layout.leftMargin:26;Layout.rightMargin:26;Layout.fillWidth:true;wrapMode:Text.Wrap
                visible:root.d.adminBusy || root.d.adminResult>0 || ((root.d.toolMode||0)&3) && !root.d.dnsHealthy
                color:root.d.adminBusy || root.d.adminResult>0 || !root.d.dnsChecking?"#ffbd98":root.dim
                text:root.d.adminBusy?root.tr2("Uygulanıyor…","Applying…"):root.d.adminResult===32?root.tr2("DNS kipini değiştirmek için önce VPN bağlantısını kes.","Disconnect the VPN before changing its DNS mode."):root.d.adminResult?root.tr2("İşlem başarısız","Operation failed")+" · "+root.d.adminResult:root.d.dnsChecking?root.tr2("Windows DNS yolu doğrulanıyor…","Verifying Windows DNS path…"):root.tr2("Windows DNS yolu doğrulanamadı","Windows DNS path unverified")}
            }
            Panel {
                Layout.fillWidth:true; Layout.leftMargin:22; Layout.rightMargin:22; implicitHeight:124
                ColumnLayout {
                    anchors.fill:parent; anchors.margins:12;spacing:5
                    RowLayout {Layout.fillWidth:true;spacing:7; LineIcon {symbol:"chart";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;text:root.tr2("Trafik Kullanımı","Traffic Usage");font.bold:true}}
                    RowLayout {Layout.fillWidth:true;spacing:7; LineIcon {symbol:"clock";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;text:root.tr2("Günlük Kullanım","Daily Usage")+"     "+root.bytes(root.d.daily)}}
                    RowLayout {Layout.fillWidth:true;spacing:7; LineIcon {symbol:"calendar";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;text:root.tr2("Aylık Kullanım","Monthly Usage")+"     "+root.bytes(root.d.monthly)}}
                    RowLayout {Layout.fillWidth:true;spacing:7; LineIcon {symbol:"server";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;text:root.tr2("Sunucu kotası","Server quota")+"     "+(!root.d.serverUsage || root.d.serverUsage.limit===undefined ? "—" : root.bytes(root.d.serverUsage.used)+" / "+(root.d.serverUsage.limit===0?root.tr2("Sınırsız","Unlimited"):root.bytes(root.d.serverUsage.limit)));color:root.dim}}

                }
            }
            Panel {Layout.columnSpan:parent.columns;Layout.fillWidth:true;Layout.leftMargin:22;Layout.rightMargin:22;implicitHeight:42
                RowLayout {anchors.fill:parent;anchors.margins:12
                    LineIcon {symbol:"verified";Layout.preferredWidth:18;Layout.preferredHeight:18}
                    Caption {text:"TYROTH Shield Protection V4";color:root.mint}
                    Item {Layout.fillWidth:true}
                    Caption {text:"TYROTH VPN   V1.4.1"}
                }
            }
            Label {Layout.leftMargin:26;visible:root.d.error!==undefined;text:"Windows · "+(root.d.error || "");color:"#ffb39c"}
        }
    }
    LazyDialog {
        id:servers
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup2; anchors.centerIn: parent; modal:true; width:Math.min(root.width-36,420)
        title:root.tr2("Sunucular","Servers");footer: Actions {}
        ColumnLayout { spacing:10
            BoundedRadioButton {text:"Frankfurt · "+root.tr2("Almanya","Germany");checked:true;onClicked:popup2.close()}
            Caption {text:root.d.serverEndpoint || ""}
            Caption {text:root.d.serverNetwork || ""}
        }
    }
    }
    LazyDialog {
        id:confirmIp
        objectName:"exitIpLoader"
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup3; anchors.centerIn: parent; width: Math.min(root.width-36,390); modal: true; title: root.tr2("Çıkış IP doğrulaması","Exit IP check")
        footer: Actions { confirm: true }
        onAccepted: vpn.verifyIp()
        contentItem: Label {wrapMode:Text.Wrap
            text:root.d.onionWanted?root.tr2("Çıkış IP adresiniz harici doğrulama hizmetiyle paylaşılır. Uygulamalar farklı çıkışlar kullanabilir.","Your exit IP is shared with an external verification service. Apps may use different exits."):
                root.tr2("IP adresin bu sorgu için api.ipify.org ile paylaşılır.","This check shares your IP address with api.ipify.org.")}

    }
    }
    LazyDialog {
        id:confirmOnionSwitch
        objectName:"onionSwitchLoader"
        sourceComponent: ThemedDialog {
            parent:root.contentItem
            objectName:"onionSwitchDialog"
            anchors.centerIn:parent; width:Math.min(root.width-36,390); modal:true
            title:"TYROTH Onion Privacy"
            footer:Actions {confirm:true}
            onAccepted:vpn.networkTool("onion",true)
            contentItem:Label {wrapMode:Text.Wrap;text:root.tr2("VPN kısa süre yeniden başlatılır. Özel bağlantı hazırlanırken trafik kilitli kalır.","The VPN will briefly restart. Traffic stays locked while the private connection is prepared.")}
        }
    }
    LazyDialog {
        id:confirmGuard
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup4; anchors.centerIn: parent; width: Math.min(root.width-36,430); modal:true
        title:root.tr2("Kalıcı ağ kilidi","Persistent network lock")
        footer: Actions { confirm: true }
        onAccepted:vpn.guard(true)
        contentItem: Label {wrapMode:Text.Wrap;text:root.tr2("Tünel kapanınca internet erişimi engellenir. Erişimi geri almak için Ayarlar’dan kilidi kaldır. Bu özellik Windows saha testini bekliyor.","Internet access is blocked after tunnel loss. Remove the lock in Settings to restore access. Windows field testing is pending.")}
    }
    }
    LazyDialog {
        id:security
        objectName: "securityLoader"
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup5; objectName:"securityDialog"; onOpened:vpn.inspect(); title:root.tr2("Güvenlik merkezi","Security center");modal:true;anchors.centerIn:parent;footer: Actions {}
        width:Math.min(root.width-32,480);height:Math.min(root.height-24,540);padding:18
        // Refresh before the verified sample expires (10 seconds). Never turn
        // an unknown or failed inspection into a false Off/Active indication.
        Timer {interval:7000;repeat:true;running:popup5.opened && root.visible && root.visibility!==Window.Minimized;onTriggered:if(!root.d.inspecting)vpn.inspect()}
        contentItem: ScrollView {
            id:securityScroll;clip:true;contentWidth:availableWidth;contentHeight:securityItems.implicitHeight
        ColumnLayout {id:securityItems;width:securityScroll.availableWidth;spacing:12
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"key";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:root.tr2("Cihaz profili","Device profile")+" · "+(root.d.activated?root.tr2("Korumalı","Protected"):root.tr2("Etkin değil","Inactive"))}}
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"lock";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:"VPN · "+(root.live?root.tr2("Güvenli bağlantı","Secure connection"):root.describeState(root.d.state||"stopped"))}}
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"lock";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:root.tr2("Ağ kilidi","Network lock")+" · "+root.guardText()} BoundedToolButton {text:root.tr2("Yenile","Refresh"); enabled:!root.d.inspecting; onClicked:vpn.inspect()} }
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"verified";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:root.tr2("TYROTH Shield V4 · Başlangıçta doğrulandı","TYROTH Shield V4 · Verified at startup")}}
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"shield";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:"Secure DNS · "+root.toolStatus(1)}}
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"adshield";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {objectName:"standardAdShieldStatus";Layout.fillWidth:true;wrapMode:Text.Wrap;text:"TYROTH AdShield · "+root.toolStatus(2)+" · "+(root.d.blocked||0)}}
            RowLayout {Layout.fillWidth:true;spacing:10; LineIcon {symbol:"network";Layout.preferredWidth:18;Layout.preferredHeight:18} Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:"DPI Bypass · "+root.toolStatus(4)}}
        }
        }
    }
    }
    LazyDialog {
        id:forgetDialog
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup6;implicitHeight:Math.max(210,forgetText.implicitHeight+150);anchors.centerIn:parent;modal:true;width:Math.min(root.width-40,440)
        title:root.tr2("Yerel cihaz kaydını sil?","Remove local device keys?")
        footer: Actions { confirm: true }
        onAccepted:vpn.forget()
        contentItem: Label {id:forgetText;wrapMode:Text.Wrap;text:root.tr2("Anahtarlar silinir. Tekrar bağlanmak için yeni kod gerekir. Sunucudaki eski cihazı yönetici ayrıca iptal etmelidir.","Keys will be deleted. You will need a new code. Ask the administrator to revoke the old server peer separately.")}
    }
    }
    Connections {
        target: typeof updates === "undefined" ? null : updates
        function onOfferedUpdate() { if(!updatePromptHost.item || !updatePromptHost.item.opened) updatePromptHost.open() }
    }
    LazyDialog {
      id: updatePromptHost
      sourceComponent: ThemedDialog {
        id:updatePrompt
        objectName: "updatePrompt"
        parent:root.contentItem
        anchors.centerIn:parent
        width:Math.min(root.width-28,440)
        modal:true
        title:root.tr2("TYROTH güncellemesi","TYROTH update")
        padding:18
        // Let Popup size its actual content item to availableWidth. An
        // unconstrained nested layout inherits the long caption's natural width.
        contentItem: ColumnLayout {
            objectName:"updateDialogContent"
            spacing:12
            Label {
                objectName:"updateVersionLabel"
                Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:0
                wrapMode:Text.Wrap
                text:typeof updates==="undefined"?"":root.tr2("Yeni sürüm hazır: ","New version available: ")+updates.version
            }
            Caption {
                objectName:"updateVerificationCaption"
                Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:0
                wrapMode:Text.Wrap
                text:root.tr2("Kurulum dosyası TYROTH RSA-3072 imzası ve SHA-256 ile doğrulanır. VPN ve aktivasyon mevcut kurucuyla korunur. Kurulum Windows UAC onayı gerektirir.","The installer is verified with TYROTH RSA-3072 and SHA-256. Existing VPN activation is handled by the upgrade installer. Windows UAC approval is required.")
            }
            Caption {
                objectName:"updateDownloadStatus"
                Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:0
                wrapMode:Text.Wrap
                visible:typeof updates!=="undefined" && (updates.status==="downloading" || updates.status==="verifying_installer")
                text:typeof updates==="undefined"?"":root.updateStatusText(updates.status,updates.version)
            }
            Caption {
                objectName:"updateErrorStatus"
                Layout.fillWidth:true;Layout.minimumWidth:0;Layout.preferredWidth:0
                wrapMode:Text.Wrap
                visible:typeof updates!=="undefined" && updates.status==="error"
                text:root.tr2("Güncelleme doğrulanamadı. Kurulum başlatılmadı.","Update verification failed; setup was not launched.")
            }
            RowLayout {
                objectName:"updateActionsRow"
                Layout.fillWidth:true
                BoundedButton {objectName:"updateLaterButton";text:root.tr2("Daha sonra","Later");onClicked:updatePrompt.close()}
                Item {Layout.fillWidth:true;Layout.minimumWidth:0}
                BoundedButton {objectName:"updateDownloadButton";visible:typeof updates!=="undefined" && !updates.downloaded;text:root.tr2("İndir","Download");enabled:typeof updates!=="undefined" && !updates.busy && updates.available;onClicked:updates.download()}
                BoundedButton {objectName:"updateInstallButton";visible:typeof updates!=="undefined" && updates.downloaded;text:root.tr2("Kur","Install");enabled:typeof updates!=="undefined" && !updates.busy;onClicked:updates.install()}
            }
        }
      }
    }
    LazyDialog {
        id:settings
        objectName: "settingsLoader"
        sourceComponent: ThemedDialog {
            parent:root.contentItem
        id: popup7; onOpened:vpn.inspect(); objectName: "settings"; anchors.centerIn: parent; height:Math.min(540,root.height-24); modal:true; width: Math.min(root.width-32,480); padding:18; title:root.tr2("Ayarlar","Settings");footer: Actions {}
        contentItem: ScrollView { id:settingsScroll;clip:true; contentWidth:availableWidth; contentHeight:settingsItems.implicitHeight
        ColumnLayout { id:settingsItems; width:settingsScroll.availableWidth; spacing:10;
            RowLayout {Layout.fillWidth:true;spacing:7;LineIcon {symbol:"shield";Layout.preferredWidth:20;Layout.preferredHeight:20} BoundedSwitch { clip:true;Layout.fillWidth:true;text:"DNS over TLS (DoT)";enabled:!root.d.adminBusy;checked:!!((root.d.desiredTools||0)&8);onClicked:vpn.networkTool("dot",!((root.d.desiredTools||0)&8))}}
            RowLayout {Layout.fillWidth:true;spacing:7;LineIcon {symbol:"language";Layout.preferredWidth:20;Layout.preferredHeight:20} BoundedSwitch { clip:true;Layout.fillWidth:true;text:root.tr2("İngilizce arayüz","English interface");checked:!!root.d.english;onToggled:vpn.setting("english",checked)}}
            RowLayout {Layout.fillWidth:true;spacing:7;LineIcon {symbol:"power";Layout.preferredWidth:20;Layout.preferredHeight:20} BoundedSwitch { clip:true;Layout.fillWidth:true;text:root.tr2("Windows ile başlat","Launch at sign-in");checked:!!root.d.startup;onToggled:vpn.setting("startup",checked)}}
            RowLayout {Layout.fillWidth:true;spacing:7;LineIcon {symbol:"network";Layout.preferredWidth:20;Layout.preferredHeight:20} BoundedSwitch { clip:true;Layout.fillWidth:true;text:root.tr2("Açılışta tüneli başlat","Connect on launch");checked:!!root.d.autoconnect;onToggled:vpn.setting("autoconnect",checked)}}
            RowLayout {Layout.fillWidth:true;spacing:7;LineIcon {symbol:"refresh";Layout.preferredWidth:20;Layout.preferredHeight:20} BoundedSwitch { clip:true;Layout.fillWidth:true;text:root.tr2("Kesintide yeniden bağlan","Reconnect after interruption");checked:!!root.d.reconnect;onToggled:vpn.setting("reconnect",checked)}}
            PanelButton {symbol:"lock";text:root.tr2("Kalıcı ağ kilidini aç","Enable persistent lock");enabled:!!root.d.running && !root.d.adminBusy && !root.d.onionWanted;onClicked:confirmGuard.open()}
            PanelButton {symbol:"unlock";text:root.tr2("Kalıcı ağ kilidini kaldır","Remove persistent lock");enabled:!root.d.adminBusy && !root.d.onionWanted;onClicked:vpn.guard(false)}
            Label {Layout.fillWidth:true;wrapMode:Text.Wrap;visible:root.d.adminBusy || root.d.adminResult>0 || root.d.error!==undefined;text:root.d.adminBusy?root.tr2("İşlem sürüyor…","Working…"):root.d.error!==undefined?"Windows · "+root.d.error:root.d.adminResult===0?root.tr2("İşlem tamamlandı","Completed"):root.tr2("İşlem hatası ","Operation error ")+root.d.adminResult}
            PanelButton {symbol:"refresh";text:root.tr2("Güncellemeleri denetle","Check for updates");enabled:typeof updates !== "undefined" && !updates.busy;onClicked:if(typeof updates !== "undefined")updates.check(true)}
            Caption {objectName:"updateStatusNotice";Layout.fillWidth:true;wrapMode:Text.Wrap;visible:typeof updates !== "undefined" && updates.status !== "idle";text:typeof updates === "undefined"?"":root.updateStatusText(updates.status,updates.version)}
            Caption { objectName:"updateNotes";Layout.fillWidth:true;wrapMode:Text.Wrap;textFormat:Text.PlainText;visible:text.length>0;text:root.updateNotes }
            PanelButton {symbol:"key";text:root.tr2("Yerel cihaz kaydını sil","Remove local device keys");enabled:!root.d.running && !root.d.adminBusy;onClicked:forgetDialog.open()}
        }
        }
    }
    }
}
