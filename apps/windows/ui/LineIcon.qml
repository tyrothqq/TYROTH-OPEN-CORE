import QtQuick
import QtQuick.Window

// The layout dimensions belong to Item: Image's implicit dimensions are
// read-only in Qt 6.12.1. The local SVG remains independent of layout size.
Item {
    id: glyph
    property string symbol: ""
    implicitWidth: 20
    implicitHeight: 20
    visible: symbol.length > 0
    // Quantize the decode size so the common icon sizes share cached SVGs.
    readonly property int pixelSize: Math.min(160, Math.max(16,
        Math.ceil(Math.max(width, height) * Screen.devicePixelRatio / 16) * 16))

    Image {
        anchors.fill: parent
        source: glyph.symbol.length ? "qrc:/icons/" + glyph.symbol + ".svg" : ""
        sourceSize: Qt.size(glyph.pixelSize, glyph.pixelSize)
        fillMode: Image.PreserveAspectFit
        smooth: true
    }
}
