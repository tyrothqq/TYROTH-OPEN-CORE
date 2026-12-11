import QtQuick.Controls
import QtQuick.Controls.Material.impl

TextField {
    id: field
    clip: true
    topInset: 0
    ContextMenu.menu: TextEditingContextMenu {
        editor: field
        delegate: BoundedMenuItem {}
    }
}
