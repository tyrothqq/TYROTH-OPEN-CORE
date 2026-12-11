import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

// Explicit opt-in lab. All account operations use the local lab controller.
Item {
    id: root
    required property bool en
    required property var controller
    readonly property var s: controller.state
    readonly property bool busy: !!s.busy
    function t(tr,eng){return en?eng:tr}
    property string revealed: ""
    function act(op,a,b){revealed="";controller.action(op,a||"",b||"",en?"en":"tr")}
    onVisibleChanged: if(!visible)revealed=""
    Timer { interval:1000;running:root.visible&&!!root.s.configured&&!root.busy&&!!root.s.challenge;repeat:true;onTriggered:root.controller.tick() }
    ScrollView {
        id:scroll; anchors.fill:parent;clip:true;contentWidth:availableWidth
        ColumnLayout {
            width:scroll.availableWidth;spacing:10
            Label {Layout.fillWidth:true;text:root.t("Anonim hesap - test ortamı","Anonymous account - laboratory");font.bold:true;font.pixelSize:22;wrapMode:Text.Wrap;color:"#65e6b3"}
            Label {Layout.fillWidth:true;wrapMode:Text.Wrap;color:"#91a9b0";text:root.t("Yalnızca sentetik test hesabı kullan. Gerçek hesap anahtarı veya canlı aktivasyon kodu girme. VPN profili kurulmaz.","Use synthetic test accounts only. Never enter a real account key or live activation code. No VPN profile is installed.")}
            ColumnLayout {
                Layout.fillWidth:true;visible:!root.s.configured
                Label {text:"HTTPS localhost:8443"}
                Label {Layout.fillWidth:true;wrapMode:Text.Wrap;text:root.t("İzole test makinesinde güvenilen sertifikanın SHA-256 parmak izini gir.","Enter the SHA-256 fingerprint of the certificate trusted in the isolated test machine.")}
                BoundedTextField {id:pin;Layout.fillWidth:true;maximumLength:64;placeholderText:"SHA-256";validator:RegularExpressionValidator{regularExpression:/^[0-9a-f]{64}$/}}
                ComboBox{id:slot;Layout.fillWidth:true;model:["Lab 1","Lab 2","Lab 3"]}
                BoundedButton{Layout.fillWidth:true;text:root.t("Test oturumunu aç","Open lab session");enabled:pin.acceptableInput&&!root.busy;onClicked:{root.controller.configure(pin.text,slot.currentIndex);pin.clear()}}
            }
            ColumnLayout {
                Layout.fillWidth:true;visible:!!root.s.configured&&root.s.phase==="EMPTY"
                ComboBox{id:mode;Layout.fillWidth:true;model:[root.t("Yeni anonim hesap","New anonymous account"),root.t("Anahtarla kurtar","Recover with key"),root.t("E-postayla kurtar","Recover with email")];enabled:!root.busy;onCurrentIndexChanged:{if(auth)auth.clear();if(number)number.clear()}}
                BoundedTextField{id:number;Layout.fillWidth:true;visible:mode.currentIndex!==0;maximumLength:19;placeholderText:root.t("Hesap numarası","Account number");enabled:!root.busy}
                BoundedTextField{id:auth;Layout.fillWidth:true;maximumLength:254;echoMode:TextInput.Password;inputMethodHints:Qt.ImhSensitiveData|Qt.ImhNoPredictiveText;enabled:!root.busy;placeholderText:mode.currentIndex===0?root.t("Test aktivasyon kodu","Lab activation code"):mode.currentIndex===1?root.t("Eski kurtarma anahtarı","Old recovery key"):root.t("Kayıtlı e-posta","Linked email")}
                BoundedButton{Layout.fillWidth:true;text:root.t("Hesabı hazırla","Prepare account");enabled:!root.busy&&auth.text.length>0;onClicked:{let a=auth.text,n=number.text;auth.clear();number.clear();saved.checked=false;if(mode.currentIndex===0)root.act("activate",a,"");else root.act(mode.currentIndex===1?"recoverKey":"recoverEmail",n,a)}}
            }
            ColumnLayout {
                Layout.fillWidth:true;visible:!!root.s.configured&&root.s.phase!=="EMPTY"&&root.s.phase!=="ERROR"
                Label{text:root.t("Hesap numarası","Account number")}
                Label{text:root.s.account||"";color:"#65e6b3";font.pixelSize:19}
                Label{Layout.fillWidth:true;wrapMode:Text.Wrap;text:root.revealed||"•••• •••• •••• ••••"}
                BoundedButton{Layout.fillWidth:true;text:root.revealed?root.t("Gizle","Hide"):root.t("Kurtarma anahtarını göster","Reveal recovery key");enabled:!root.busy;onClicked:root.revealed=root.revealed?"":root.controller.backupKey()}
                Label{Layout.fillWidth:true;visible:root.s.phase==="BACKUP";wrapMode:Text.Wrap;text:root.t("Yeni anahtarını sakla. Kurtarma sonucunu doğrulamadan eski yedeği silme.","Save the new key. Keep the old backup until recovery is verified.")}
                BoundedCheckBox{id:saved;visible:root.s.phase==="BACKUP";text:root.t("Yedeği kaydettim","I saved the backup");enabled:!root.busy}
                BoundedButton{Layout.fillWidth:true;visible:root.s.phase==="BACKUP";enabled:saved.checked&&!root.busy;text:root.t("Yedeği onayla","Confirm backup");onClicked:root.act("confirm")}
                BoundedButton{Layout.fillWidth:true;visible:root.s.phase==="READY"&&root.s.mode!=="EMAIL";enabled:!root.busy;text:root.t("Test işlemini gönder","Submit test operation");onClicked:root.act("submit")}
                BoundedButton{Layout.fillWidth:true;visible:(root.s.phase==="READY"||root.s.phase==="SUBMITTED")&&root.s.mode==="EMAIL";enabled:!root.busy&&!root.s.challenge;text:root.s.phase==="SUBMITTED"?root.t("Yeni kod iste (60 sn sonra)","Request fresh code (after 60s)"):root.t("Doğrulama kodu iste","Request verification code");onClicked:root.act("emailStart")}
                Label{Layout.fillWidth:true;visible:root.s.phase==="SUBMITTED";wrapMode:Text.Wrap;text:root.t("İşlem sonucu belirsiz. Önce durumu sorgula. E-posta kurtarmasında gerekirse aynı kayıt için yeni kod iste.","Result uncertain. Check status first. For email recovery, request a fresh code for the same saved record if necessary.")}
                Label{Layout.fillWidth:true;visible:root.s.phase==="VERIFIED";wrapMode:Text.Wrap;text:root.t("Test hesabı doğrulandı (VPN etkin değil)","Lab identity verified (VPN not activated)")}
                Label{Layout.fillWidth:true;visible:root.s.phase==="VERIFIED";wrapMode:Text.Wrap;text:root.s.linked?root.t("E-posta kurtarma bağlı","Email recovery linked"):root.t("İsteğe bağlı e-posta kurtarma kapalı","Optional email recovery is off")}
                BoundedTextField{id:email;Layout.fillWidth:true;visible:root.s.phase==="VERIFIED"&&!root.s.linked;enabled:!root.busy&&!root.s.challenge;maximumLength:254;placeholderText:root.t("E-posta (isteğe bağlı)","Email (optional)")}
                BoundedButton{Layout.fillWidth:true;visible:email.visible;enabled:!root.busy&&!root.s.challenge&&email.text.length>0;text:root.t("E-posta bağla ve kod iste","Link email and request code");onClicked:{let v=email.text;email.clear();root.act("link",v)}}
                BoundedButton{Layout.fillWidth:true;visible:root.s.phase==="VERIFIED"&&!!root.s.linked;enabled:!root.busy;text:root.t("E-posta bağlantısını kaldır","Unlink email");onClicked:root.act("unlink")}
                BoundedButton{Layout.fillWidth:true;visible:root.s.phase==="SUBMITTED"||root.s.phase==="VERIFIED";enabled:!root.busy;text:root.t("Durumu doğrula","Verify status");onClicked:root.act("status")}
                Label{Layout.fillWidth:true;visible:!!root.s.challenge;wrapMode:Text.Wrap;text:root.t("Uygunsa kod gönderilir. Kodu gir.","If eligible, a code will be sent. Enter the code.")}
                BoundedTextField {
                    id:otp
                    Layout.fillWidth:true
                    visible:!!root.s.challenge;enabled:!root.busy
                    echoMode:TextInput.Password;maximumLength:6
                    validator:RegularExpressionValidator {regularExpression:/^[0-9]{6}$/}
                    placeholderText:root.t("6 haneli kod","6-digit code")
                }
                BoundedButton{Layout.fillWidth:true;visible:otp.visible;enabled:!root.busy&&otp.acceptableInput;text:root.t("Kodu doğrula","Verify code");onClicked:{let v=otp.text;otp.clear();root.act("otp",v)}}
            }
            BusyIndicator{running:root.busy;visible:running;Layout.alignment:Qt.AlignHCenter}
            Label{Layout.fillWidth:true;visible:!!root.s.error;wrapMode:Text.Wrap;color:"#ffbf99";text:root.t("İşlem doğrulanamadı. Kayıt korunuyor; canlı hesap etkilenmedi.","Operation could not be verified. Saved state is preserved; the live account was not affected.")}
            BoundedButton{Layout.fillWidth:true;visible:!!root.s.configured;enabled:!root.busy;text:root.t("Test oturumunu kapat","Close lab session");onClicked:{root.revealed="";saved.checked=false;auth.clear();email.clear();otp.clear();root.controller.closeSession()}}
        }
    }
}
