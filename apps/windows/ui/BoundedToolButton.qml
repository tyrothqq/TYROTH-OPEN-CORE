import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material

ToolButton {
    id: control
    clip: true
    hoverEnabled: true
    background: Rectangle {
        implicitWidth: control.Material.touchTarget
        implicitHeight: 40
        radius: 8
        color: !control.enabled ? "transparent" : control.down ? "#26594b" :
               control.hovered ? "#23423f" : "transparent"
        border.width: control.visualFocus ? 1 : 0
        border.color: "#a4ffda"
    }
}
