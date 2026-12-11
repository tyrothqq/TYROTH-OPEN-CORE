import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material.impl

RadioButton {
    id: radio
    clip: true
    hoverEnabled: true
    indicator: RadioIndicator {
        control: radio
        x: radio.text ? (radio.mirrored ? radio.width-width-radio.rightPadding : radio.leftPadding)
                        : radio.leftPadding+(radio.availableWidth-width)/2
        y: radio.topPadding+(radio.availableHeight-height)/2
    }
    background: BoundedFeedback { control: radio }
}
