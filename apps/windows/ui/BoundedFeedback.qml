import QtQuick

Rectangle {
    required property Item control
    radius: 8
    color: control.enabled && (control.hovered || control.down) ? "#1865e6b3" : "transparent"
    border.width: control.visualFocus ? 1 : 0
    border.color: "#a4ffda"
}
