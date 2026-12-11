import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

ScrollView {
    id: page
    required property var controller
    required property bool en
    readonly property var snapshot: controller.accountState
    readonly property int phase: snapshot.phase || 0
    readonly property bool busy: !!snapshot.busy
    readonly property bool live: controller.accountLive
    readonly property bool pilot: !!controller.accountPilot
    readonly property bool recoveryVisible: !!snapshot.recovery && visible
    readonly property alias installedRecoveryDialog: installedPrompt
    property int copyResult: 0
    onSnapshotChanged: copyResult=0
    clip: true
    contentWidth: availableWidth
    contentHeight: form.implicitHeight
    ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
    ScrollBar.vertical.policy: ScrollBar.AsNeeded
    function t(tr,eng){return en?eng:tr}
    function formattedAccount(value){
        return String(value || "").replace(/^([0-9]{4})([0-9]{4})([0-9]{4})([0-9]{4})$/, "$1 $2 $3 $4")
    }
    function normalizedEmail(value){
        const address=value.trim()
        const at=address.lastIndexOf("@")
        return address.slice(0,at)+address.slice(at).toLowerCase()
    }
    function validEmail(value){
        const address = value.trim()
        const parts = address.split("@")
        if (address.length > 254 || parts.length !== 2 || parts[0].length > 64 || parts[1].length > 190 ||
            !/^[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\.[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+)*$/.test(parts[0])) return false
        const labels = parts[1].split(".")
        return labels.length >= 2 && labels.every(label =>
            /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/.test(label))
    }
    component RecoveryDialog: Dialog {
        id: prompt
        property bool canConfirm: !page.busy
        parent: Overlay.overlay
        anchors.centerIn: parent
        width: Math.min(400, parent ? parent.width - 24 : 400)
        modal: true
        focus: true
        clip: true
        padding: 16
        background: Rectangle { radius: 12; color: "#121f28"; border.color: "#31484d" }
        Overlay.modal: Rectangle { color: "#aa040b10" }
        header: Label {
            text: prompt.title
            leftPadding: 16; rightPadding: 16; topPadding: 16
            color: "#edf5f4"; font.bold: true; wrapMode: Text.Wrap
        }
        footer: DialogButtonBox {
            BoundedButton { text: page.t("İptal","Cancel"); DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
            BoundedButton { objectName: "recoveryConfirm"; text: page.t("Tamam","OK"); enabled: prompt.canConfirm; DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole }
        }
    }
    component AccountButton: BoundedButton {
        id: control
        clip: true
        property bool outlined: false
        property bool quiet: false
        Layout.fillWidth: true
        implicitHeight: 48
        leftPadding: 14
        rightPadding: 14
        font.pixelSize: 14
        font.weight: Font.Medium
        background: Rectangle {
            radius: 10
            color: !control.enabled ? (control.outlined ? "transparent" : "#26373d") :
                   control.down ? "#26594b" :
                   control.hovered ? "#23423f" :
                   control.outlined || control.quiet ? "transparent" : "#293B43"
            border.width: control.visualFocus ? 2 : 1
            border.color: control.visualFocus ? "#a4ffda" :
                          control.outlined ? (control.enabled ? "#65E6B3" : "#426760") :
                          control.quiet ? "#31484d" : "transparent"
        }
        contentItem: RowLayout {
            spacing: 8
            Item { Layout.fillWidth: true }
            LineIcon {
                symbol: control.outlined ? "copy" : ""
                Layout.preferredWidth: 18
                Layout.preferredHeight: 18
                opacity: control.enabled ? 1 : 0.5
            }
            Label {
                Layout.maximumWidth: Math.max(0, control.availableWidth-(control.outlined ? 26 : 0))
                text: control.text
                font: control.font
                color: !control.enabled ? "#91A9B0" : control.outlined ? "#65E6B3" : "#edf5f4"
                elide: Text.ElideRight
                verticalAlignment: Text.AlignVCenter
            }
            Item { Layout.fillWidth: true }
        }
    }
    function submit(){
        if (useEmail.checked) {
            const address=normalizedEmail(authorization.text)
            const accountNumber=number.text
            authorization.clear()
            number.clear()
            controller.accountAction("recover-email",address,accountNumber)
            return
        }
        const first=recover.checked?number.text:authorization.text
        const second=recover.checked?authorization.text:""
        authorization.clear()
        number.clear()
        controller.accountAction(recover.checked?"recover":"create",first,second)
    }

    ColumnLayout {
        id: form
        width: page.availableWidth
        spacing: 12
        Label {
            Layout.fillWidth: true
            wrapMode: Text.Wrap
            color: "#91a9b0"
            font.pixelSize: 13
            text: page.live?"":page.t("Canlı anonim hesap kapalı. Burada yalnızca yerel prova yapabilirsin. Sentetik veri kullan.","Live anonymous accounts are closed. Use synthetic data for this local rehearsal.")
            visible: !page.live
        }
        ColumnLayout {
            Layout.fillWidth: true
            visible: page.phase===2
            BoundedCheckBox {
                id: recover
                visible: !page.pilot
                text: page.t("Kurtarma anahtarı kullan","Use recovery key")
                onToggled: { if(checked)useEmail.checked=false; authorization.clear(); number.clear() }
            }
            BoundedCheckBox {
                id: useEmail
                visible:page.live && !page.pilot
                checked:page.pilot
                text:page.t("Kurtarma e-postası kullan","Use recovery email")
                onToggled: { if(checked)recover.checked=false; authorization.clear(); number.clear() }
            }
            BoundedTextField {
                id: number
                Layout.fillWidth: true
                visible: recover.checked||useEmail.checked
                maximumLength: 19
                validator: RegularExpressionValidator {regularExpression: /^(?:[0-9]{16}|[0-9]{4}(?: [0-9]{4}){3})$/}
                placeholderText: page.t("Hesap numarası","Account number")
            }
            BoundedTextField {
                id: authorization
                Layout.fillWidth: true
                maximumLength: useEmail.checked?254:43
                echoMode: useEmail.checked?TextInput.Normal:TextInput.Password
                inputMethodHints: Qt.ImhSensitiveData|Qt.ImhNoPredictiveText
                validator: RegularExpressionValidator {
                    regularExpression: useEmail.checked ? /^[^\s@]+@[^\s@]+\.[^\s@]+$/ :
                        recover.checked ? /^[A-Za-z0-9_-]{43}$/ : /^(?:[0-9a-fA-F]{32}|[0-9a-fA-F]{4}(?:-[0-9a-fA-F]{4}){7})$/
                }
                placeholderText: useEmail.checked?page.t("Kurtarma e-postası","Recovery email"):
                    recover.checked?page.t("Kurtarma anahtarı","Recovery key"):page.t("Aktivasyon kodu","Activation code")
                onAccepted: if(prepare.enabled)page.submit()
            }
            PanelButton {
                id: prepare
                Layout.fillWidth: true
                text: page.t("Hesabı hazırla","Prepare account")
                enabled: !page.busy && authorization.acceptableInput && (!useEmail.checked || page.validEmail(authorization.text)) && (!(recover.checked||useEmail.checked) || number.acceptableInput)
                onClicked: page.submit()
            }
        }
        PanelButton {
            objectName: "prepareLegacyAccount"
            Layout.fillWidth: true
            visible: page.phase===3 && (!page.pilot || !!page.snapshot.migrationAllowed)
            enabled: !page.busy
            text: page.t("Mevcut cihaz için hesap hazırla","Prepare an account for this device")
            onClicked: page.controller.accountAction("migrate")
        }
        Label {
            objectName: "accountLegacyNotice"
            Layout.fillWidth: true
            wrapMode: Text.Wrap
            visible: page.pilot && page.phase===3 && !page.snapshot.migrationAllowed
            color: "#91a9b0"
            text: page.t("Mevcut VPN etkin. Bu cihaz için pilot hesap geçiş izni gerekli. Pilot e-posta kurtarmasını temiz bir test kurulumunda kullan.",
                         "Your VPN is active. Account migration needs pilot permission for this device. Use pilot email recovery on a clean test installation.")
        }
        Label {
            objectName: "accountNumberLabel"
            Layout.fillWidth: true
            wrapMode: Text.Wrap
            visible: page.phase>=4
            color: "#65E6B3"
            font.pixelSize: 14
            text: page.t("Hesap numarası","Account number")+" · "+page.formattedAccount(page.snapshot.account)
        }
        Label {
            objectName:"accountRecoveryValue"
            Layout.fillWidth:true
            wrapMode:Text.WrapAnywhere
            visible:page.phase>=4
            font.pixelSize:14
            color:"#edf5f4"
            text:page.recoveryVisible?page.snapshot.recovery:(page.phase>=4?"•".repeat(43):"")
        }
        AccountButton {
            objectName:"accountReveal"
            visible:page.phase>=4
            enabled:!page.busy
            text:page.recoveryVisible?page.t("Anahtarı gizle","Hide key"):page.t("Kurtarma anahtarını göster","Reveal recovery key")
            onClicked:if(page.recoveryVisible)page.controller.hideAccountKey();else page.controller.accountAction("reveal")
        }
        AccountButton {
            objectName: "accountCopyRecovery"
            outlined:true
            visible:page.phase>=4
            enabled:!page.busy && page.recoveryVisible
            text:page.t("Kurtarma anahtarını kopyala","Copy recovery key")
            onClicked:page.copyResult=page.controller.copyAccountRecovery()?1:-1
        }
        Label {
            objectName:"accountCopyStatus"
            Layout.fillWidth:true
            wrapMode:Text.Wrap
            font.pixelSize:13
            visible:page.recoveryVisible && page.copyResult!==0
            color:page.copyResult===1?"#65e6b3":"#ffbf99"
            text:page.copyResult===1?page.t("Kopyalandı","Copied"):page.t("Pano kullanılamıyor. Tekrar dene.","Clipboard unavailable. Try again.")
        }
        BoundedCheckBox {
            id:saved
            visible:page.phase===4
            enabled:!page.busy
            font.pixelSize:14
            text:page.t("Yedeği kaydettim","I saved the backup")
        }
        AccountButton {
            visible:page.phase===4
            enabled:!page.busy && saved.checked
            text:page.t("Yedeği onayla","Confirm backup")
            onClicked:{saved.checked=false;page.controller.accountAction("confirm")}
        }
        Label {
            Layout.fillWidth:true
            wrapMode:Text.Wrap
            visible:!page.live && page.phase===5
            text:page.t("Yerel prova yedeği onaylandı.","Local rehearsal backup confirmed.")
        }
        PanelButton {
            Layout.fillWidth:true
            visible:page.live && (page.phase===6 || (page.phase===5 && !page.snapshot.emailRecovery))
            enabled:!page.busy
            text:page.t("Hesabı doğrula","Verify account")
            onClicked:page.controller.accountAction("advance")
        }
        Loader {
            Layout.fillWidth:true
            active:page.live && page.phase===5 && !!page.snapshot.emailRecovery
            visible: active
            sourceComponent:ColumnLayout {
                AccountButton {
                    text:page.t("Kurtarma kodu gönder","Send recovery code")
                    enabled:!page.busy
                    onClicked:page.controller.accountAction("send-recovery-email",page.en?"en":"tr")
                }
                BoundedTextField {
                    id:recoveryOtp
                    Layout.fillWidth:true
                    visible:!!page.snapshot.mailPending
                    maximumLength:6
                    echoMode:TextInput.Password
                    inputMethodHints:Qt.ImhDigitsOnly|Qt.ImhSensitiveData|Qt.ImhNoPredictiveText
                    validator:RegularExpressionValidator { regularExpression:/^[0-9]{6}$/ }
                    placeholderText:page.t("Altı haneli kurtarma kodu","Six-digit recovery code")
                }
                AccountButton {
                    visible:!!page.snapshot.mailPending
                    enabled:!page.busy && recoveryOtp.acceptableInput
                    text:page.t("Kurtarmayı doğrula","Verify recovery")
                    onClicked:{
                        const code=recoveryOtp.text
                        recoveryOtp.clear()
                        page.controller.accountAction("confirm-recovery-email",code)
                    }
                }
            }
        }
        AccountButton {
            quiet:true
            visible:!page.live && page.phase>=4
            enabled:!page.busy
            text:page.t("Prova kaydını sil","Discard rehearsal draft")
            onClicked:confirmDiscard.open()
        }
        Loader {
            Layout.fillWidth:true
            active:page.live && !!page.snapshot.mailAllowed && page.phase===7
            visible: active
            sourceComponent: ColumnLayout {
                Label {
                    objectName:"recoveryEmailStatus"
                    visible:!!page.snapshot.mailKnown
                    Layout.fillWidth:true
                    wrapMode:Text.Wrap
                    text:page.snapshot.maskedEmail?page.t("Kurtarma e-postası","Recovery email")+" · "+page.snapshot.maskedEmail:
                                                 page.t("Kurtarma e-postası bağlı değil.","No recovery email linked.")
                }
                AccountButton {
                    objectName:"loadRecoveryEmail"
                    quiet:true
                    enabled:!page.busy
                    text:page.snapshot.mailKnown?page.t("E-posta durumunu yenile","Refresh email status"):
                                                 page.t("Kurtarma e-postasını yönet","Manage recovery email")
                    onClicked:page.controller.accountAction("email-settings")
                }
                BoundedTextField {
                    id:emailAddress
                    visible:!!page.snapshot.mailKnown
                    Layout.fillWidth:true
                    maximumLength:254
                    inputMethodHints:Qt.ImhEmailCharactersOnly|Qt.ImhSensitiveData|Qt.ImhNoPredictiveText
                    placeholderText:page.snapshot.maskedEmail?page.t("Yeni kurtarma e-postası","New recovery email"):
                                                            page.t("İsteğe bağlı kurtarma e-postası","Optional recovery email")
                }
                AccountButton {
                    visible:emailAddress.visible
                    text:page.t("Doğrulama kodu gönder","Send verification code")
                    enabled:!page.busy && page.validEmail(emailAddress.text)
                    onClicked:{
                        const address=page.normalizedEmail(emailAddress.text)
                        emailAddress.clear()
                        page.controller.accountAction("link-email",address,page.en?"en":"tr")
                    }
                }
                BoundedTextField {
                    id:emailCode
                    Layout.fillWidth:true
                    visible:!!page.snapshot.mailPending
                    maximumLength:6
                    echoMode:TextInput.Password
                    inputMethodHints:Qt.ImhDigitsOnly|Qt.ImhSensitiveData|Qt.ImhNoPredictiveText
                    validator:RegularExpressionValidator { regularExpression:/^[0-9]{6}$/ }
                    placeholderText:page.t("Altı haneli kod","Six-digit code")
                }
                AccountButton {
                    visible:!!page.snapshot.mailPending
                    enabled:!page.busy && emailCode.acceptableInput
                    text:page.t("E-postayı doğrula","Verify email")
                    onClicked:{
                        const code=emailCode.text
                        emailCode.clear()
                        page.controller.accountAction("verify-email",code)
                    }
                }
                AccountButton {
                    quiet:true
                    visible:!!page.snapshot.mailKnown && !!page.snapshot.maskedEmail
                    enabled:!page.busy
                    text:page.t("Kurtarma e-postasını kaldır","Remove recovery email")
                    onClicked:confirmUnlink.open()
                }
            }
        }
        BusyIndicator {running: page.busy;visible:running;Layout.alignment:Qt.AlignHCenter}
        AccountButton {
            objectName:"installedRecoveryButton"
            visible:page.live && ((page.phase===7 && !!page.snapshot.mailAllowed)||!!page.snapshot.installedRecovery)
            enabled:!page.busy
            text:page.snapshot.installedRecovery?page.t("Yeni kurtarma hazırlığı","Prepare a fresh recovery"):
                                                   page.t("Bu cihazdaki hesabı kurtar","Recover the account on this device")
            onClicked:{installedAddress.clear();installedPrompt.open()}
        }
        Label {
            Layout.fillWidth:true
            visible:!!page.snapshot.installedRecovery
            wrapMode:Text.Wrap
            text:page.t("Kodu doğrulamadan önce VPN bağlantısını kapat. Doğrulama cihazın VPN anahtarını değiştirir. Tamamlandığında yeniden bağlan.",
                        "Disconnect the VPN before confirming the code. Verification rotates the device VPN key. Reconnect after completion.")
        }
        AccountButton {
            visible:!!page.snapshot.installedRecovery && page.phase!==6
            enabled:!page.busy
            text:page.t("Kurtarma hazırlığını iptal et","Cancel recovery preparation")
            onClicked:page.controller.accountAction("discard")
        }
        Label {
            objectName: "accountOperationNotice"
            Layout.fillWidth:true
            wrapMode:Text.Wrap
            color:"#ffbf99"
            visible:!!page.snapshot.error
            text: {
                switch(page.snapshot.error){
                case 3: return page.t("Hesap hizmetine şu anda erişilemiyor.","The account service is currently unavailable.")
                case 4: return page.t("Bu Windows kullanıcısının hesap erişimi yok.","This Windows user has no account access.")
                case 5: return page.t("Bu hesap işlemi kapalı.","This account operation is closed.")
                case 6: return page.t("Hesap veya cihaz izin verilen pilot kapsamına uymuyor.","The account or device is outside the authorized pilot scope.")
                case 7: return page.t("Bu kurulum için pilot hesap tanımlanmamış.","A pilot account is not configured for this installation.")
                case 8: return page.t("Kod geçersiz, kullanılmış veya süresi dolmuş. Gerekirse yeni kod iste.","The code is invalid, used or expired. Request a new code if needed.")
                case 9: return page.t("VPN bağlantısını kapatıp hesap işlemini yeniden dene.","Disconnect the VPN and retry the account operation.")
                case 10: return page.t("Yeni profil hazır. Hesabı doğrula düğmesiyle bekleyen kurtarmayı tamamla.","The new profile is ready. Select Verify account to finish the pending recovery.")
                default: return page.t("Hesap işlemi doğrulanamadı.","The account operation could not be verified.")
                }
            }
        }
        BoundedButton {
            Layout.fillWidth:true
            visible:!!page.snapshot.error
            enabled:!page.busy
            text:page.t("Durumu yeniden denetle","Check status again")
            onClicked:page.controller.accountAction("status")
        }
    }
    RecoveryDialog {
        id:installedPrompt
        objectName: "installedRecoveryPrompt"
        canConfirm: !page.busy && page.validEmail(installedAddress.text)
        onOpened: installedAddress.forceActiveFocus()
        title:page.t("E-postayla kurtarma","Recover by email")
        contentItem:BoundedTextField {
            id:installedAddress
            objectName: "installedRecoveryAddress"
            maximumLength:254
            placeholderText:page.t("Kayıtlı kurtarma e-postası","Registered recovery email")
            inputMethodHints:Qt.ImhEmailCharactersOnly|Qt.ImhSensitiveData|Qt.ImhNoPredictiveText
            onAccepted: if (installedPrompt.canConfirm) installedPrompt.accept()
        }
        onAccepted:{
            const address=page.normalizedEmail(installedAddress.text)
            installedAddress.clear()
            if(!page.busy && page.validEmail(address))page.controller.accountAction("recover-email",address,page.snapshot.account)
        }
        onRejected:installedAddress.clear()
    }
    RecoveryDialog {
        id:confirmUnlink
        title:page.t("Kurtarma e-postası kaldırılsın mı?","Remove the recovery email?")
        onAccepted:if(!page.busy && page.snapshot.mailAllowed && page.snapshot.maskedEmail)page.controller.accountAction("unlink-email")
    }
    RecoveryDialog {
        id:confirmDiscard
        title:page.t("Prova kaydı silinsin mi?","Discard the rehearsal draft?")
        onAccepted:page.controller.accountAction("discard")
    }
}
