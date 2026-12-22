// visor overlay: hosts Panel.qml in a layer-shell window and talks to visord.
//   run:    qs -p ./ui/shell.qml
//   toggle: qs -p ./ui/shell.qml ipc call visor toggle
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland

ShellRoot {
    id: root
    property var st: null
    property string lastResult: ""
    property bool open: false

    // Match Hyprland's general:gaps_out so the panel lines up with windows.
    readonly property int gap: 8
    readonly property int panelWidth: 400
    readonly property int glow: 8     // room for Glass's outer glow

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
                    root.lastResult = (m.ok ? "✓ " : "✗ ") + m.action + (m.arg ? " " + m.arg : "") + (m.output ? ": " + m.output : "")
            }
        }
        onConnectionStateChanged: if (!connected) retry.start()
        onError: retry.start()
    }
    Timer { id: retry; interval: 2000; onTriggered: sock.connected = true }

    function act(name, arg) {
        root.lastResult = "… " + name + (arg ? " " + arg : "")
        sock.write(JSON.stringify({ action: name, arg: arg }) + "\n")
        sock.flush()
    }

    PanelWindow {
        visible: root.open
        // Left edge, full height. Normal exclusion mode respects waybar's
        // exclusive zone, so the panel runs from below the bar to the bottom.
        anchors { left: true; top: true; bottom: true }
        margins { left: root.gap - root.glow; top: root.gap - root.glow; bottom: root.gap - root.glow }
        exclusionMode: ExclusionMode.Normal
        exclusiveZone: 0          // float over windows; don't push them aside
        implicitWidth: root.panelWidth + 2 * root.glow
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "visor"
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.OnDemand

        Panel {
            id: panel
            // inset so the glow drawn outside the panel isn't clipped
            x: root.glow; y: root.glow
            width: root.panelWidth
            height: parent.height - 2 * root.glow
            focus: true
            st: root.st
            result: root.lastResult
            connected: sock.connected
            onAction: (name, arg) => root.act(name, arg)
            Keys.onEscapePressed: root.open = false
        }
    }
}
