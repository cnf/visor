import QtQuick

Text {
    // Every text size in the UI is multiplied by this: one knob for "bigger".
    readonly property real textScale: 1.25

    property int size: 13
    property int weight: Font.Normal
    property bool tabular: false
    color: "#f1edf5"
    font.family: "Inter"
    font.pixelSize: Math.round(size * textScale)
    font.weight: weight
    font.features: tabular ? { "tnum": 1 } : {}
    elide: Text.ElideRight
}
