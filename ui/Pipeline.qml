// link → gateway → dns → internet → portal. Always five stops; stops the
// daemon never reached (because an earlier one failed) are drawn hollow.
import QtQuick

Item {
    id: pl
    property var checks: []
    Theme { id: t }
    implicitHeight: 54

    readonly property var steps: ["link", "gateway", "dns", "internet", "portal"]
    readonly property real stepW: width / steps.length

    function find(n) {
        for (const c of checks || [])
            if (c.name === n || (n === "portal" && (c.name === "captive" || c.name === "http")))
                return c
        return null
    }
    function tint(c, n) {
        if (!c) return t.faint
        if (c.ok) return t.good
        return n === "gateway" ? t.warn : t.bad   // a silent gateway is only a hint
    }

    Repeater {
        model: pl.steps.length - 1
        Rectangle {
            id: seg
            required property int index
            readonly property var c: pl.find(pl.steps[index + 1])
            x: pl.stepW * (index + 0.5) + 9
            width: pl.stepW - 18
            y: 8; height: 2; radius: 1
            color: Qt.alpha(pl.tint(seg.c, pl.steps[index + 1]), seg.c ? 0.5 : 0.3)
        }
    }
    Repeater {
        model: pl.steps
        Item {
            id: stop
            required property string modelData
            required property int index
            readonly property var c: pl.find(modelData)
            readonly property color tc: pl.tint(c, modelData)
            x: pl.stepW * index
            width: pl.stepW
            height: pl.height
            Rectangle {
                x: (parent.width - 10) / 2; y: 4
                width: 10; height: 10; radius: 5
                color: stop.c ? stop.tc : "transparent"
                border.width: stop.c ? 0 : 1.5
                border.color: stop.tc
            }
            Label {
                id: stepName
                anchors.horizontalCenter: parent.horizontalCenter
                y: 21
                text: stop.modelData
                size: 11
                color: stop.c && !stop.c.ok ? stop.tc : t.muted
            }
            Label {
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.top: stepName.bottom
                text: !stop.c ? "" : stop.c.rtt_ms ? stop.c.rtt_ms.toFixed(0) + " ms" : stop.c.ok ? "up"
                    : stop.modelData === "gateway" ? "no reply" : "fail"
                size: 10
                color: t.faint
                tabular: true
            }
        }
    }
}
