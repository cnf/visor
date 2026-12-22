// Headless preview of the real Panel.qml: renders each given state JSON side
// by side on a stand-in wallpaper and saves a PNG.
//   ui/preview/render.sh out.png a.json [b.json ...]
import QtQuick
import ".."

Rectangle {
    id: root
    readonly property var args: Qt.application.arguments
    readonly property int sep: args.indexOf("--")
    readonly property string out: args[sep + 1]
    readonly property var files: args.slice(sep + 2)

    width: files.length * 436 + 36
    height: 1000
    gradient: Gradient {
        orientation: Gradient.Horizontal
        GradientStop { position: 0; color: "#8f3fb8" }
        GradientStop { position: 0.5; color: "#d45cc0" }
        GradientStop { position: 1; color: "#6c2f9c" }
    }

    function load(f) {
        const x = new XMLHttpRequest()
        x.open("GET", "file://" + f, false)
        x.send()
        return JSON.parse(x.responseText)
    }

    Row {
        id: row
        x: 36; y: 36
        spacing: 36
        Repeater {
            model: root.files
            Panel {
                required property string modelData
                width: 400
                height: 928   // full-height panel, as on screen
                st: root.load(modelData)
            }
        }
    }

    Timer { interval: 700; running: true; onTriggered: root.grabToImage(r => { r.saveToFile(root.out); Qt.quit() }) }
}
