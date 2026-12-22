import QtQuick

Text {
    property int size: 13
    property int weight: Font.Normal
    property bool tabular: false
    color: "#f1edf5"
    font.family: "Inter"
    font.pixelSize: size
    font.weight: weight
    font.features: tabular ? { "tnum": 1 } : {}
    elide: Text.ElideRight
}
