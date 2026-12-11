import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

// Approved design reference; isolated component, not wired to live activation.
// Parent owns request state, server deadline and all authorization decisions.
Rectangle {
    id: root
    required property bool en
    required property string maskedEmail
    property bool busy: false
    property bool expired: false
    property bool resendAvailable: false
    property string errorMessage: ""
    signal verifyRequested(string otp)
    signal resendRequested()
    signal backRequested()
    function t(tr, eng) { return en ? eng : tr }
    color: "#212121"; border.color: "#3d3d3d"; radius: 16
    implicitWidth: 460; implicitHeight: form.implicitHeight+40
    ColumnLayout {
        id: form
        anchors.left: parent.left; anchors.right: parent.right
        anchors.top: parent.top; anchors.margins: 20
        spacing: 12
        Image {
            source: "qrc:/icons/verified.svg"
            Layout.preferredWidth: 36; Layout.preferredHeight: 36
            Layout.alignment: Qt.AlignHCenter
        }
        Label {
            text: "TYROTH VPN"; color: "#66e7b4"; font.pixelSize: 23; font.bold: true
            Layout.alignment: Qt.AlignHCenter
        }
        Label {
            Layout.fillWidth: true; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap
            text: root.t("Güvenli yeniden aktivasyon", "Secure reactivation")
            color: "#eeeeee"; font.bold: true; font.pixelSize: 18
        }
        Label {
            Layout.fillWidth: true; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap
            text: root.t("Kayıtlı e-posta adresinize doğrulama kodu gönderildi.",
                         "A verification code was sent to your registered email.")
            color: "#cccccc"
        }
        Label {
            Layout.fillWidth: true; horizontalAlignment: Text.AlignHCenter; elide: Text.ElideMiddle
            text: root.maskedEmail; color: "#eeeeee"; font.bold: true
        }
        Item {
            Layout.alignment: Qt.AlignHCenter; Layout.preferredHeight: 48
            Layout.preferredWidth: Math.min(form.width, 282)
            RowLayout {
                anchors.fill: parent; spacing: 7
                Repeater {
                    model: 6
                    delegate: Rectangle {
                        required property int index
                        Layout.fillWidth: true; Layout.fillHeight: true
                        radius: 7; color: "#222222"; border.width: 1
                        border.color: otp.activeFocus && index === Math.min(otp.text.length,5) ? "#66e7b4" : "#454545"
                        Label {
                            anchors.centerIn: parent; text: otp.text.charAt(parent.index)
                            font.bold: true; font.pixelSize: 22; color: "#eeeeee"
                        }
                    }
                }
            }
            BoundedTextField {
                id: otp
                objectName: "recoveryOtpInput"
                anchors.fill: parent; color: "transparent"; selectionColor: "transparent"; selectedTextColor: "transparent"
                background: Item {}
                cursorDelegate: Item {}
                maximumLength: 6
                inputMethodHints: Qt.ImhDigitsOnly | Qt.ImhNoPredictiveText | Qt.ImhSensitiveData
                validator: RegularExpressionValidator { regularExpression: /^[0-9]{0,6}$/ }
                enabled: !root.busy && !root.expired
                Accessible.name: root.t("Altı haneli doğrulama kodu","Six-digit verification code")
                onAccepted: if (verify.enabled) verify.clicked()
            }
        }
        BoundedButton {
            id: verify
            objectName: "recoveryOtpVerify"
            Layout.fillWidth: true; implicitHeight: 52
            enabled: otp.text.length===6 && otp.acceptableInput && !root.busy && !root.expired
            text: root.t("Doğrula ve etkinleştir","Verify and activate")
            contentItem: Label {
                text: verify.text; color: "#10231d"; font.bold: true
                horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter
            }
            background: Rectangle {radius: 8; color: verify.enabled?"#66e7b4":"#557268"}
            onClicked: { const value=otp.text; otp.clear(); root.verifyRequested(value) }
        }
        Label {
            Layout.fillWidth: true; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap
            text: root.expired ? root.t("Kodun süresi doldu.", "The code has expired.") :
                                 root.t("Kod 5 dakika geçerlidir.", "Code is valid for 5 minutes.")
            color: "#cccccc"
        }
        Label {
            Layout.fillWidth: true; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap
            visible: root.errorMessage.length>0; text: root.errorMessage; color: "#ffbf99"
        }
        RowLayout {
            Layout.alignment: Qt.AlignHCenter
            BoundedButton {
                text: root.t("Yeniden gönder","Resend code")
                enabled: root.resendAvailable && !root.busy
                onClicked: {otp.clear(); root.resendRequested()}
            }
            BoundedButton {
                text: root.t("Geri","Back"); enabled: !root.busy
                onClicked: {otp.clear(); root.backRequested()}
            }
        }
    }
}
