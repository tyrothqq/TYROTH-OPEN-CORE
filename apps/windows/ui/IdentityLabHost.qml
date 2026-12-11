import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts
ApplicationWindow {
    id:root;visible:true;width:500;height:700;title:"TYROTH - LOCAL IDENTITY LAB";color:"#0B1319"
    Material.theme:Material.Dark;Material.accent:"#65E6B3"
    property bool en:false
    onClosing:function(event){event.accepted=!identityLab.state.busy}
    ColumnLayout{
        anchors.fill:parent;anchors.margins:20
        BoundedButton{text:root.en?"Türkçe":"English";onClicked:root.en=!root.en;Layout.alignment:Qt.AlignRight}
        IdentityLab{controller:identityLab;en:root.en;Layout.fillWidth:true;Layout.fillHeight:true}
    }
}
