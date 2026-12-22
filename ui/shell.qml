// Quickshell overlay for visord. Pure renderer: all logic lives in the daemon.
//   run:    qs -p ./ui/shell.qml
//   toggle: qs -p ./ui/shell.qml ipc call visor toggle
import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Io
import Quickshell.Wayland

ShellRoot {
    id: root
    property var st: null          // latest state from visord
    property string lastResult: ""
    property bool open: false

    readonly property color bg: "#e6161821"
    readonly property color fg: "#c8ccd4"
    readonly property color dim: "#6b7280"
    readonly property color ok: "#7ec699"
    readonly property color warn: "#e5c07b"
    readonly property color bad: "#e06c75"
    function lvl(l) { return l === "bad" ? bad : l === "warn" ? warn : l === "ok" ? ok : fg }
    function pctColor(v, w, b) { return v >= b ? bad : v >= w ? warn : fg }

    IpcHandler {
        target: "visor"
        function toggle(): void { root.open = !root.open }
        function show(): void { root.open = true }
        function hide(): void { root.open = false }
    }

    Socket {
        id: sock
        path: (Quickshell.env("XDG_RUNTIME_DIR") || "/run/user/1000") + "/visor.sock"
        connected: true
        parser: SplitParser {
            onRead: line => {
                let m
                try { m = JSON.parse(line) } catch (e) { return }
                if (m.type === "state") root.st = m
                else if (m.type === "result")
                    root.lastResult = (m.ok ? "✓ " : "✗ ") + m.action + (m.arg ? " " + m.arg : "") + ": " + m.output.split("\n").slice(0, 4).join("  ")
            }
        }
        onConnectionStateChanged: if (!connected) retry.start()
        onError: retry.start()
    }
    Timer { id: retry; interval: 2000; onTriggered: sock.connected = true }

    function act(action, arg) {
        root.lastResult = "… " + action + (arg ? " " + arg : "")
        sock.write(JSON.stringify({ action: action, arg: arg || "" }) + "\n")
        sock.flush()
    }

    PanelWindow {
        visible: root.open
        anchors { top: true; right: true }
        margins { top: 8; right: 8 }
        exclusionMode: ExclusionMode.Ignore
        implicitWidth: 460
        implicitHeight: body.implicitHeight + 24
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "visor"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.OnDemand

        Rectangle {
            anchors.fill: parent
            color: root.bg
            radius: 10
            border.color: "#33ffffff"
            focus: true
            Keys.onEscapePressed: root.open = false

            ColumnLayout {
                id: body
                anchors { fill: parent; margins: 12 }
                spacing: 8

                Text {
                    visible: !root.st
                    text: sock.connected ? "waiting for data…" : "visord not running (" + sock.path + ")"
                    color: root.bad
                }

                // ---- findings: the "what's wrong" summary, first
                Repeater {
                    model: root.st ? root.st.findings : []
                    Text {
                        required property var modelData
                        Layout.fillWidth: true
                        wrapMode: Text.WordWrap
                        text: "● " + modelData.text
                        color: root.lvl(modelData.level)
                        font.bold: modelData.level === "bad"
                    }
                }

                Section { title: "CPU" }
                Text {
                    visible: !!root.st
                    color: root.fg
                    textFormat: Text.StyledText
                    text: {
                        if (!root.st) return ""
                        const c = root.st.cpu
                        return `<b>${c.usage.toFixed(0)}%</b>  ·  ${c.freq_mhz}/${c.max_freq_mhz} MHz  ·  `
                            + `<font color="${root.pctColor(c.temp_c, 85, 95)}">${c.temp_c.toFixed(0)}°C</font>  ·  `
                            + `RAM ${c.mem_used_pct.toFixed(0)}%<br>`
                            + `<font color="${root.dim}">pressure cpu ${c.psi.cpu} mem ${c.psi.mem} io ${c.psi.io}  ·  ${c.epp}</font>`
                    }
                }
                ProcTable {
                    rows: root.st ? root.st.cpu.top.slice(0, 5).map(p => [p.name, p.cpu.toFixed(0) + "%", p.rss_mb + " MB"]) : []
                }

                Section { title: "GPU" }
                Text {
                    visible: !!root.st
                    color: root.fg
                    textFormat: Text.StyledText
                    text: {
                        if (!root.st) return ""
                        const g = root.st.gpu, p = root.st.power
                        return `<b>${g.busy}%</b>  ·  ${g.sclk_mhz} MHz  ·  ${g.temp_c.toFixed(0)}°C  ·  GTT ${g.gtt_mb} MB  ·  SoC ${g.power_w.toFixed(1)} W<br>`
                            + `<font color="${root.dim}">` + (!p.has_battery ? "" : p.on_ac ? `on AC  ·  battery ${p.battery_pct}%` : `battery ${p.battery_pct}%  ·  draw ${p.draw_w.toFixed(1)} W`) + `</font>`
                    }
                }
                ProcTable {
                    rows: root.st && root.st.gpu.top ? root.st.gpu.top.map(p => [p.name, p.busy.toFixed(0) + "%", p.mem_mb + " MB"]) : []
                }

                Section { title: "Network" }
                Text {
                    visible: !!root.st
                    color: root.st && root.st.net.online ? root.ok : root.bad
                    text: root.st ? root.st.net.verdict + "  (" + root.st.net.iface + " via " + root.st.net.gateway + ")" : ""
                }
                Flow {
                    Layout.fillWidth: true
                    spacing: 6
                    Repeater {
                        model: root.st ? root.st.net.checks : []
                        Rectangle {
                            required property var modelData
                            radius: 4
                            color: "#22ffffff"
                            implicitWidth: chk.implicitWidth + 10
                            implicitHeight: chk.implicitHeight + 4
                            Text {
                                id: chk
                                anchors.centerIn: parent
                                color: modelData.ok ? root.ok : root.bad
                                font.pixelSize: 11
                                text: modelData.name + (modelData.rtt_ms ? " " + modelData.rtt_ms.toFixed(0) + "ms" : "")
                                    + (modelData.ok ? "" : " ✗")
                            }
                        }
                    }
                }

                Section { title: "Tailscale" }
                Text {
                    visible: !!root.st
                    color: root.st && root.st.tailscale.backend === "Running" ? root.ok : root.warn
                    text: {
                        if (!root.st) return ""
                        const t = root.st.tailscale
                        if (!t.available) return t.error
                        return t.backend + "  ·  " + t.self + " " + t.self_ip + "  ·  " + t.tailnet
                    }
                }
                RowLayout {
                    visible: root.st && root.st.tailscale.available
                    spacing: 6
                    Btn {
                        label: root.st && root.st.tailscale.backend === "Running" ? "down" : "up"
                        onClicked: root.act("ts-" + label)
                    }
                    Btn { label: "netcheck"; onClicked: root.act("ts-netcheck") }
                    Btn { label: "clear exit node"; onClicked: root.act("ts-exit-node", "") }
                    Btn { label: "recheck net"; onClicked: root.act("refresh") }
                }
                Repeater {
                    model: root.st && root.st.tailscale.peers ? root.st.tailscale.peers.slice(0, 10) : []
                    RowLayout {
                        required property var modelData
                        Layout.fillWidth: true
                        spacing: 6
                        Text {
                            Layout.fillWidth: true
                            color: modelData.online ? root.fg : root.dim
                            elide: Text.ElideRight
                            text: (modelData.online ? "● " : "○ ") + modelData.name
                                + (modelData.exit_node ? "  [exit]" : "")
                                + (modelData.online ? (modelData.direct ? "  direct" : "  relay " + modelData.relay) : "")
                        }
                        Btn { visible: modelData.online; label: "ping"; onClicked: root.act("ts-ping", modelData.name) }
                        Btn {
                            visible: modelData.exit_option && !modelData.exit_node
                            label: "use exit"
                            onClicked: root.act("ts-exit-node", modelData.name)
                        }
                    }
                }
                Text {
                    visible: root.lastResult !== ""
                    Layout.fillWidth: true
                    wrapMode: Text.WrapAnywhere
                    maximumLineCount: 4
                    color: root.dim
                    font.family: "monospace"
                    font.pixelSize: 11
                    text: root.lastResult
                }
            }
        }
    }

    component Section: Text {
        property string title
        text: title
        color: root.dim
        font.bold: true
        font.pixelSize: 11
        font.letterSpacing: 1.5
        Layout.topMargin: 4
    }

    component ProcTable: ColumnLayout {
        property var rows: []
        Layout.fillWidth: true
        spacing: 1
        Repeater {
            model: rows
            RowLayout {
                required property var modelData
                Layout.fillWidth: true
                Text { Layout.fillWidth: true; text: modelData[0]; color: root.fg; elide: Text.ElideRight; font.family: "monospace"; font.pixelSize: 12 }
                Text { Layout.preferredWidth: 50; horizontalAlignment: Text.AlignRight; text: modelData[1]; color: root.fg; font.family: "monospace"; font.pixelSize: 12 }
                Text { Layout.preferredWidth: 70; horizontalAlignment: Text.AlignRight; text: modelData[2]; color: root.dim; font.family: "monospace"; font.pixelSize: 12 }
            }
        }
    }

    component Btn: Rectangle {
        property string label
        signal clicked
        radius: 4
        color: ma.containsMouse ? "#44ffffff" : "#22ffffff"
        implicitWidth: t.implicitWidth + 12
        implicitHeight: t.implicitHeight + 6
        Text { id: t; anchors.centerIn: parent; text: label; color: root.fg; font.pixelSize: 11 }
        MouseArea { id: ma; anchors.fill: parent; hoverEnabled: true; onClicked: parent.clicked() }
    }
}
