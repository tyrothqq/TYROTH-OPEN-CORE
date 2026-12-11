import QtQuick
import QtQuick.Controls
BoundedButton {
    id: control
    property bool primary: false
    property string symbol: ""
    implicitHeight: 44
    leftPadding: 16
    rightPadding: 16
    background: Rectangle {
        radius: 9
        color: !control.enabled ? "#26373d" : control.down ? "#26594b" : control.primary ? "#59f3b0" : control.hovered ? "#23423f" : "#193239"
        border.color: control.visualFocus ? "#a4ffda" : control.enabled ? "#426760" : "#374a4e"
        border.width: control.visualFocus ? 2 : 1
    }
    contentItem: Label {
        text: control.text
        color: !control.enabled ? "#bcc9ca" : control.primary && !control.down ? "#071b15" : "#edf5f4"
        font: control.font
        leftPadding: control.symbol.length ? 26 : 0
        horizontalAlignment: control.symbol.length ? Text.AlignLeft : Text.AlignHCenter
        LineIcon { symbol:control.symbol; width:18;height:18; anchors.left:parent.left; anchors.verticalCenter:parent.verticalCenter; opacity:control.enabled?1:0.6 }
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
    }
}
