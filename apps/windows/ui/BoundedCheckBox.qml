import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material.impl

CheckBox {
    id: check
    clip: true
    hoverEnabled: true
    indicator: CheckIndicator {
        control: check
        x: check.text ? (check.mirrored ? check.width-width-check.rightPadding : check.leftPadding)
                        : check.leftPadding+(check.availableWidth-width)/2
        y: check.topPadding+(check.availableHeight-height)/2
    }
    background: BoundedFeedback { control: check }
}
