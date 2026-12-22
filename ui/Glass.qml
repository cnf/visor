// Translucent panel with a soft orange glow, mimicking Hyprland's
// shadow { color = ff6700ee } on the active window.
import QtQuick

Item {
    id: g
    property color glow: "#ff6700"
    property color fill: "#d9130f19"
    property int glowSize: 7
    property int radius: 9

    Repeater {
        model: g.glowSize
        Rectangle {
            required property int index
            anchors.fill: parent
            anchors.margins: -(index + 1)
            radius: g.radius + index + 1
            color: "transparent"
            border.width: 1
            border.color: Qt.alpha(g.glow, 0.5 * Math.pow(1 - index / g.glowSize, 2.2))
        }
    }
    Rectangle {
        anchors.fill: parent
        radius: g.radius
        color: g.fill
        border.width: 1
        border.color: Qt.alpha(g.glow, 0.9)
    }
}
