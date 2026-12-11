import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material

Button {
    id: control
    clip: true
    hoverEnabled: true
    background: Rectangle {
        implicitWidth: 64
        implicitHeight: control.Material.buttonHeight
        radius: height / 2
        color: control.Material.buttonColor(control.Material.theme, control.Material.background,
            control.Material.accent, control.enabled, control.flat, control.highlighted, control.checked)
        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            color: !control.enabled ? "transparent" : control.down ? "#3065e6b3"
                   : control.hovered ? "#1865e6b3" : "transparent"
            border.width: control.visualFocus ? 2 : 0
            border.color: "#a4ffda"
        }
    }
}
