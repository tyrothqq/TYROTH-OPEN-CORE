import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

// Offline preparation only. Controller must validate canonically and commit
// through the protected local vault. No production mutation or profile change.
Item {
    id: root
    required property bool en
    property bool busy: false
    signal prepareRequested(string account, string recoveryKey)
    signal cancelRequested()
    function t(tr, eng) { return en ? eng : tr }
    function clearInputs() { number.text = ""; key.text = "" }
    onVisibleChanged: if (!visible) clearInputs()
    ScrollView {
        anchors.fill: parent; clip: true; contentWidth: availableWidth
        ColumnLayout {
            width: Math.max(1, parent.width - 48)
            x: 24; spacing: 12
            Label { text: root.t("Hesabını kurtar", "Recover your account"); color: "#e7edef"; font.bold: true; font.pixelSize: 24 }
            Label {
                text: root.t("Hesap numarası ve kurtarma anahtarı gerekir. Bu ekran yalnızca hazırlık yapar; mevcut bağlantın değişmez.",
                             "Enter your account number and recovery key. This screen only prepares recovery; your current connection is unchanged.")
                color: "#91a9b0"; wrapMode: Text.Wrap; Layout.fillWidth: true
            }
            Label { text: root.t("Hesap numarası", "Account number"); color: "#91a9b0" }
            BoundedTextField {
                id: number; Layout.fillWidth: true; enabled: !root.busy; maximumLength: 19
                validator: RegularExpressionValidator { regularExpression: /^([0-9]{16}|[0-9]{4}( [0-9]{4}){3})$/ }
                inputMethodHints: Qt.ImhNoPredictiveText | Qt.ImhSensitiveData
                Accessible.name: root.t("Hesap numarası", "Account number")
            }
            Label { text: root.t("Kurtarma anahtarı", "Recovery key"); color: "#91a9b0" }
            BoundedTextField {
                id: key; Layout.fillWidth: true; enabled: !root.busy; maximumLength: 43; echoMode: TextInput.Password
                validator: RegularExpressionValidator { regularExpression: /^[A-Za-z0-9_-]{43}$/ }
                inputMethodHints: Qt.ImhSensitiveData | Qt.ImhNoPredictiveText | Qt.ImhHiddenText
                Accessible.name: root.t("Kurtarma anahtarı", "Recovery key")
            }
            Label { text: root.t("Anahtarını paylaşma. Kurtarma tamamlanana kadar eski yedeğini sakla.", "Do not share your key. Keep your old backup until recovery is verified."); color: "#91a9b0"; wrapMode: Text.Wrap; Layout.fillWidth: true }
            BoundedButton {
                text: root.t("Kurtarma hazırlığı", "Prepare recovery")
                enabled: !root.busy && number.acceptableInput && key.acceptableInput
                Layout.fillWidth: true; implicitHeight: 52
                onClicked: {
                    const account = number.text.replace(/ /g, "")
                    const secret = key.text
                    root.clearInputs()
                    root.prepareRequested(account, secret)
                }
            }
            BoundedButton { text: root.t("Vazgeç", "Cancel"); enabled: !root.busy; Layout.fillWidth: true; onClicked: { root.clearInputs(); root.cancelRequested() } }
        }
    }
}
