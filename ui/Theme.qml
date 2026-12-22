// Shared palette for the concepts. Instantiate with `Theme { id: t }`.
import QtQuick

QtObject {
    readonly property color main: "#ff6700"     // brand: glow, emphasis
    readonly property color accent: "#0098ff"   // data: bars, links
    // Panel background, #AARRGGBB: the first two hex digits are opacity
    // (d9 ≈ 85 %, b3 ≈ 70 %, 80 = 50 %). Lower = more of Hyprland's blur shows.
    readonly property color glass: "#d9130f19"
    readonly property color text: "#f1edf5"
    readonly property color muted: "#a49bb3"
    readonly property color faint: "#6b6279"
    readonly property color hair: "#1fffffff"
    readonly property color good: "#3ddc97"
    readonly property color warn: "#ffc23d"
    readonly property color bad: "#ff4d5e"
    readonly property int radius: 9             // decoration:rounding

    function sev(l) { return l === "bad" ? bad : l === "warn" ? warn : l === "ok" ? good : muted }
    // worst finding level among the given areas: "bad" | "warn" | ""
    function worst(findings, areas) {
        let w = ""
        for (const f of findings || []) {
            if (areas.indexOf(f.area) < 0) continue
            if (f.level === "bad") return "bad"
            if (f.level === "warn") w = "warn"
        }
        return w
    }
    function level(v, w, b) { return v >= b ? bad : v >= w ? warn : text }
    function size(mb) { return mb >= 1024 ? (mb / 1024).toFixed(1) + " GB" : mb + " MB" }
}
