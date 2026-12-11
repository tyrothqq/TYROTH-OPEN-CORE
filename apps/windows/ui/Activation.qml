import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts
Item {
    id: page
    required property var d
    required property bool en
    property bool labMode: false
    property bool accountAvailable: false
    signal labRequested()
    signal accountRequested()
    function t(tr,eng){return en?eng:tr}
    function message(k){
        switch(k){
        case 400: case 422:return t("Kod biçimini kontrol et.","Check the code format.")
        case 403:return t("Kod geçersiz, kullanılmış veya süresi dolmuş.","Code is invalid, expired or already used.")
        case 409:return t("Cihaz kaydı çakışıyor. Yöneticiyle iletişime geç.","Device registration conflict. Contact the administrator.")
        case 429:return t("İstek sınırına ulaşıldı. Bir süre sonra tekrar dene.","Rate limit reached. Try again later.")
        case 503:return t("Sunucu cihazı hazırlayamadı. Aynı cihaz ve kodla kurtarma gerekebilir.","Provisioning unavailable. Recovery may require this device and code.")
        case 495:return t("Sunucunun TLS kimliği doğrulanamadı.","Server TLS identity could not be verified.")
        case 460:return t("Sunucu profili doğrulamadan geçmedi.","Server profile failed validation.")
        case 550:return t("Aktivasyon hizmetine erişilemiyor. Kurulumu ve operatör iznini kontrol et.","Activation service unavailable. Check installation and operator permissions.")
        case 553:return t("Kurulum bütünlüğü doğrulanamadı. Güvenilir kurucuyla onarın.","Integrity check failed. Repair using the trusted installer.")
        case 551:case 552:return t("Yerel anahtar veya profil kaydedilemedi. Kurulumu kontrol et.","Local key or profile unavailable. Check the installation.")
        case 598:return t("Yanıt alınamadı. Kod kullanılmış olabilir. Aynı cihaz anahtarı saklandı. Yeniden denemeden önce yöneticiden kaydı kontrol etmesini iste.","Response lost. The code may be consumed. Your device key was retained. Ask your administrator to check before retrying.")
        default:return k?t("Aktivasyon tamamlanamadı.","Activation did not complete."):""
        }
    }
    ScrollView {
        id: viewport; anchors.fill: parent; clip: true; contentWidth: availableWidth
        Item {
            width: viewport.availableWidth; height: Math.max(viewport.availableHeight, form.implicitHeight+48)
            ColumnLayout {
        id: form; anchors.centerIn: parent; width: Math.min(parent.width-48,460); spacing:14
        Image {source:"qrc:/assets/tyroth.png";Layout.preferredWidth:70;Layout.preferredHeight:70}
        Label {text:"TYROTH VPN";font.letterSpacing:3;font.bold:true;color:"#65edaf"}
        Label {text:page.t("Cihazını etkinleştir","Activate your device");font.pixelSize:30;font.bold:true}
        Label {Layout.fillWidth:true;wrapMode:Text.Wrap;color:"#acbec3";text:page.t("Yöneticinden aldığın 32 karakterli kodu gir. Bu bilgisayar için güvenli bir cihaz anahtarı oluşturulur.","Enter your 32-character activation code. A device key will be created for this computer.")}
        Label {text: page.t("Aktivasyon kodu","Activation code"); color:"#b6c9cb"}
        BoundedTextField {id:code; objectName:"activationCode"; Layout.fillWidth:true; implicitHeight:48
            leftPadding:12;rightPadding:12; font.family:"Consolas";font.pixelSize:Math.min(16,Math.floor((form.width-28)/26));selectByMouse:true
            readonly property bool emptyCode: text.replace(/-/g,"").length===0
            color: emptyCode && !activeFocus ? "transparent" : "#f1f8f6";selectionColor:"#238461";selectedTextColor:"#ffffff"
            background: Rectangle {radius:8;color:"#101e26";border.width:code.activeFocus?2:1;border.color:code.activeFocus?"#59f3b0":"#49666c"}
            Label {
                anchors.left:parent.left;anchors.leftMargin:12;anchors.verticalCenter:parent.verticalCenter
                visible:code.emptyCode && !code.activeFocus
                text: page.t("32 haneli kod","32-character code");color:"#98aeb5"
            }
            inputMask:">HHHH-HHHH-HHHH-HHHH-HHHH-HHHH-HHHH-HHHH;_"
            enabled:!page.labMode&&!page.d.activating;Accessible.name:page.t("Aktivasyon kodu","Activation code")
            onActiveFocusChanged: if(activeFocus && emptyCode)cursorPosition=0
            onReleased: if(emptyCode)cursorPosition=0
            onAccepted:if(go.enabled)go.clicked()
        }
        PanelButton {id:go;objectName:"activate";Layout.fillWidth:true;primary:true;enabled:!page.labMode&&code.acceptableInput&&!page.d.activating
            text:page.d.activating?page.t("Etkinleştiriliyor…","Activating…"):page.t("Etkinleştir","Activate")
            onClicked:{vpn.activate(code.text);code.clear()}
        }
        BoundedButton {
            Layout.fillWidth:true
            visible:page.labMode
            text:page.t("Anonim hesap (test)","Anonymous account (lab)")
            onClicked:page.labRequested()
        }
        BoundedButton {
            Layout.fillWidth:true
            visible:page.accountAvailable && !page.labMode
            enabled:!page.d.activating
            text:page.t("Anonim hesap","Anonymous account")
            onClicked:page.accountRequested()
        }
        BusyIndicator {running:!!page.d.activating;visible:running;Layout.alignment:Qt.AlignHCenter}
        Label {Layout.fillWidth:true;wrapMode:Text.Wrap;color:"#ffbf99";visible:text.length>0;text:page.message(page.d.activationResult||0)}
        ColumnLayout {
            PanelButton {objectName:"health";text:page.t("Sunucu durumunu kontrol et","Check server status");enabled:!page.d.checking;onClicked:vpn.health()}
            Label {visible:text.length>0;text:page.d.checking?"…":page.d.online===undefined?"":page.d.online?page.t("Çevrimiçi","Online"):page.t("Doğrulanamadı","Unverified");color:"#9db1b7"}
        }
        BoundedToolButton {text:page.en?"Türkçe":"English";onClicked:vpn.setting("english",!page.en)}
    }
    }
    }
}
