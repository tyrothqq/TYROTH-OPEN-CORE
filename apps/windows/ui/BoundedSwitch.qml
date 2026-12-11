import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Controls.Material.impl

Switch {
    id: toggle
    clip: true
    hoverEnabled: true
    // Keep Material's track, handle and layout; supply ordinary scene-graph
    // geometry for the interaction paint.
    indicator: SwitchIndicator {
        control: toggle
        x: toggle.text ? (toggle.mirrored ? toggle.width-width-toggle.rightPadding : toggle.leftPadding)
                        : toggle.leftPadding+(toggle.availableWidth-width)/2
        y: toggle.topPadding+(toggle.availableHeight-height)/2
    }
    background: BoundedFeedback { control: toggle }
}
