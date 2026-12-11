import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

// RC5 reference view. No activation transport; controller must own durable
// backup acknowledgement, clear secrets and protect clipboard handling.
Item {
    id: root
    required property bool en
    required property string accountNumber
    required property string recoveryKey
    property bool busy: false
    property bool backupRequired: true
    property bool reveal: false
    signal confirmRequested()
    signal copyRequested(string value, bool sensitive)
    function t(tr, eng) { return en ? eng : tr }
    onVisibleChanged: if (!visible) { reveal = false; if (acknowledged) acknowledged.checked = false }
    onAccountNumberChanged: { reveal = false; if (acknowledged) acknowledged.checked = false }
    onRecoveryKeyChanged: { reveal = false; if (acknowledged) acknowledged.checked = false }
    onBusyChanged: if (busy) reveal = false
    ScrollView {
        id: view
        anchors.fill: parent; clip: true; contentWidth: availableWidth
        Item {
            width: view.availableWidth
            height: Math.max(view.availableHeight, form.implicitHeight + 48)
            ColumnLayout {
                id: form
                anchors.centerIn: parent
                width: Math.min(parent.width - 48, 460)
                spacing: 12
                Image { source: "qrc:/assets/tyroth.png"; Layout.preferredWidth: 64; Layout.preferredHeight: 64; Layout.alignment: Qt.AlignHCenter }
                Label { text: "TYROTH"; color: "#65e6b3"; font.bold: true; font.pixelSize: 27; Layout.alignment: Qt.AlignHCenter }
                Label { text: "ANONYMOUS IDENTITY"; color: "#91a9b0"; Layout.alignment: Qt.AlignHCenter }
                Label {
                    text: root.t("Anonim kimliğini yedekle", "Back up your anonymous identity")
                    font.pixelSize: 22; font.bold: true; color: "#e7edef"
                    Layout.fillWidth: true; wrapMode: Text.Wrap; horizontalAlignment: Text.AlignHCenter
                }
                Label {
                    text: root.t("E-posta zorunlu değildir. Hesabını kurtarabilmek için numaranı ve anahtarını güvenli bir yerde sakla.",
                                 "No email is required. Keep your number and recovery key somewhere safe.")
                    Layout.fillWidth: true; wrapMode: Text.Wrap; color: "#91a9b0"; horizontalAlignment: Text.AlignHCenter
                }
                Rectangle {
                    Layout.fillWidth: true; implicitHeight: details.implicitHeight + 28; radius: 10
                    color: "#11292e"; border.color: "#293b43"
                    ColumnLayout {
                        id: details; anchors.fill: parent; anchors.margins: 14; spacing: 8
                        Label { text: root.t("Hesap numarası", "Account number"); color: "#91a9b0" }
                        BoundedTextField {
                            text: root.accountNumber; readOnly: true; selectByMouse: true
                            Layout.fillWidth: true; color: "#65e6b3"; font.pixelSize: 19
                            Accessible.name: root.t("Anonim hesap numarası", "Anonymous account number")
                        }
                        BoundedButton {
                            text: root.t("Numarayı kopyala", "Copy account number"); enabled: !root.busy
                            onClicked: root.copyRequested(root.accountNumber, false)
                            Layout.fillWidth: true
                        }
                        Label { text: root.t("Kurtarma anahtarı", "Recovery key"); color: "#91a9b0" }
                        BoundedTextField {
                            text: root.reveal ? root.recoveryKey : ""
                            placeholderText: "•••• •••• •••• ••••"
                            readOnly: true; selectByMouse: root.reveal
                            Layout.fillWidth: true; color: "#e7edef"
                            inputMethodHints: Qt.ImhSensitiveData | Qt.ImhNoPredictiveText
                            Accessible.name: root.t("Kurtarma anahtarı", "Recovery key")
                        }
                        RowLayout {
                            Layout.fillWidth: true
                            BoundedButton {
                                text: root.reveal ? root.t("Gizle", "Hide") : root.t("Göster", "Reveal")
                                enabled: !root.busy; onClicked: root.reveal = !root.reveal
                                Layout.fillWidth: true
                            }
                            BoundedButton {
                                text: root.t("Anahtarı kopyala", "Copy key")
                                enabled: root.reveal && !root.busy
                                onClicked: root.copyRequested(root.recoveryKey, true)
                                Layout.fillWidth: true
                            }
                        }
                    }
                }
                Label {
                    text: root.t("Anahtarını paylaşma. Panoya kopyaladığında dikkatli ol. Kurtarma sırasında sonuç doğrulanana kadar eski ve yeni yedeği sakla.",
                                 "Do not share your key. Be careful with your clipboard. During recovery, retain old and new backups until completion is verified.")
                    color: "#91a9b0"; wrapMode: Text.Wrap; Layout.fillWidth: true
                }
                RowLayout {
                    Layout.fillWidth: true; visible: root.backupRequired
                    BoundedCheckBox { id: acknowledged; enabled: !root.busy; Accessible.name: root.t("Yedek kaydedildi", "Backup saved") }
                    Label {
                        text: root.t("Numaramı ve kurtarma anahtarımı kaydettim.", "I saved my account number and recovery key.")
                        Layout.fillWidth: true; wrapMode: Text.Wrap; color: "#e7edef"
                    }
                }
                BoundedButton {
                    text: root.t("Yedeği onayla", "Confirm backup")
                    visible: root.backupRequired; enabled: acknowledged.checked && !root.busy
                    Layout.fillWidth: true; implicitHeight: 50
                    onClicked: { root.reveal = false; root.confirmRequested() }
                }
                Label {
                    visible: !root.backupRequired
                    text: root.t("Yedek onaylandı. Aktivasyon sonucu henüz doğrulanmadı.", "Backup confirmed. Activation has not yet been verified.")
                    color: "#91a9b0"; Layout.fillWidth: true; wrapMode: Text.Wrap
                }
                Label {
                    text: root.t("E-posta kurtarma daha sonra isteğe bağlı olarak eklenebilir.", "Email recovery may be added later as an option.")
                    color: "#91a9b0"; font.pixelSize: 12; Layout.fillWidth: true; wrapMode: Text.Wrap
                    horizontalAlignment: Text.AlignHCenter
                }
            }
        }
    }
}
