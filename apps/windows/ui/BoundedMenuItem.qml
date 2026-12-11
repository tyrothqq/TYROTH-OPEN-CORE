import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material

MenuItem {
    id: control
    clip: true
    background: Rectangle {
        implicitWidth: 200
        implicitHeight: control.Material.menuItemHeight
        color: control.down ? "#3065e6b3" : control.highlighted ? control.Material.listHighlightColor : "transparent"
        border.width: control.visualFocus ? 1 : 0
        border.color: "#a4ffda"
    }
}
