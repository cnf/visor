// Panel: the visor content. A pure view over `st` (one visord state object).
// It emits action(name, arg) and the host (shell.qml) sends it to visord.
//
// Layout: headline (worst finding) → big readouts → cause card (only when
// the compute side has a problem) → network row → tailscale row.
// Every finding appears exactly once.
import QtQuick
import QtQuick.Layouts

Item {
    id: c
    property var st: null
    property bool connected: true
    property string result: ""
    signal action(string name, string arg)

    Theme { id: t }

    readonly property bool ready: !!st
    readonly property var cpu: ready ? st.cpu : ({ top: [], psi: {} })
    readonly property var gpu: ready ? st.gpu : ({})
    readonly property var pwr: ready ? st.power : ({})
    readonly property var net: ready ? st.net : ({ checks: [] })
    readonly property var ts: ready ? st.tailscale : ({ peers: [] })
    readonly property var peers: ts.peers || []
    readonly property var quota: ready && st.quota ? st.quota : ({ accounts: [] })

    readonly property var problems: ready ? (st.findings || []).filter(f => f.level !== "ok") : []
    readonly property var hero: problems.length ? problems[0] : null
    readonly property string worst: problems.some(f => f.level === "bad") ? "bad" : problems.length ? "warn" : "ok"
    readonly property var compute: ["cpu", "mem", "io", "gpu", "power"]
    readonly property var cause: problems.find(f => compute.indexOf(f.area) >= 0) || null

    property string selectedPeer: ""
    readonly property var sel: peers.find(p => p.name === selectedPeer) || null

    function n(v) { return v || 0 }
    function lvl(areas) { return ready ? t.worst(st.findings, areas) : "" }
    function rest(areas) {
        return problems.filter(f => f !== hero && areas.indexOf(f.area) >= 0
            && !/^Tailscale is /.test(f.text))   // the row header already says it
    }
    function tintFor(areas) { const l = lvl(areas); return l ? t.sev(l) : t.text }
    function cap(s) { return s ? s.charAt(0).toUpperCase() + s.slice(1) : "" }
    function ago(ts) { const m = Math.round((st.time - ts) / 60); return m < 1 ? "just now" : m + "m ago" }
    // Headline number: remaining share of the tightest subscription window.
    function quotaSummary() {
        let best = null
        for (const a of quota.accounts || [])
            for (const w of a.windows || [])
                if (w.limit_usd === undefined && (!best || w.used > best.used)) best = w
        return best ? Math.round((1 - best.used) * 100) + "% left" : ""
    }

    implicitHeight: body.implicitHeight + 44
    Glass { anchors.fill: parent; fill: t.glass }

    // Scrolls only if the content is taller than the panel (small screens).
    Flickable {
        anchors.fill: parent
        contentHeight: body.implicitHeight + 44
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        interactive: contentHeight > height

        ColumnLayout {
            id: body
            x: 22; y: 22
            width: parent.width - 44
            spacing: 0

            // ---- headline ------------------------------------------------------
            RowLayout {
                Layout.fillWidth: true
                spacing: 7
                Rectangle {
                    implicitWidth: 7; implicitHeight: 7; radius: 3.5
                    color: !c.connected ? t.bad : !c.ready ? t.faint : t.sev(c.worst)
                }
                Label {
                    Layout.fillWidth: true
                    text: !c.connected ? "visord not running"
                        : !c.ready ? "Waiting for data"
                        : c.problems.length === 0 ? "All clear"
                        : c.problems.length === 1 ? "1 issue" : c.problems.length + " issues"
                    color: !c.connected ? t.bad : !c.ready ? t.muted : t.sev(c.worst)
                    size: 12; weight: Font.DemiBold
                }
                Label { text: c.ready ? c.st.host : ""; color: t.faint; size: 12 }
            }
            Label {
                visible: c.ready
                Layout.fillWidth: true
                Layout.topMargin: 8
                text: c.hero ? c.cap(c.hero.text) : "Nothing needs attention"
                wrapMode: Text.WordWrap
                size: 20; weight: Font.DemiBold; lineHeight: 1.15
            }

            // ---- big readouts --------------------------------------------------
            RowLayout {
                visible: c.ready
                Layout.fillWidth: true
                Layout.topMargin: 26
                spacing: 0
                Big {
                    label: "cpu"; value: c.n(c.cpu.usage).toFixed(0); unit: "%"
                    note: c.n(c.cpu.temp_c).toFixed(0) + "°C"
                    tint: c.tintFor(["cpu", "io"]); frac: c.n(c.cpu.usage) / 100
                }
                Big {
                    label: "memory"; value: c.n(c.cpu.mem_used_pct).toFixed(0); unit: "%"
                    note: c.n(c.cpu.swap_used_mb) > 0 ? c.cpu.swap_used_mb + " MB swap" : "no swap"
                    tint: c.tintFor(["mem"]); frac: c.n(c.cpu.mem_used_pct) / 100
                }
                Big {
                    label: "gpu"; value: c.n(c.gpu.busy).toFixed(0); unit: "%"
                    note: c.n(c.gpu.power_w).toFixed(0) + " W soc"
                    tint: c.tintFor(["gpu"]); frac: c.n(c.gpu.busy) / 100
                }
                Big {
                    readonly property bool onBat: !!c.pwr.has_battery && !c.pwr.on_ac
                    visible: !!c.pwr.has_battery
                    label: onBat ? "draw" : "battery"
                    value: onBat ? c.n(c.pwr.draw_w).toFixed(0) : String(c.n(c.pwr.battery_pct))
                    unit: onBat ? "W" : "%"
                    note: onBat ? c.n(c.pwr.battery_pct) + "% left" : (c.pwr.bat_status || "").toLowerCase()
                    tint: c.tintFor(["power"])
                    frac: onBat ? Math.min(1, c.n(c.pwr.draw_w) / 35) : c.n(c.pwr.battery_pct) / 100
                }
            }

            // ---- cause: only when the compute side has a problem ---------------
            Card {
                visible: !!c.cause
                Layout.topMargin: 18
                lvl: c.lvl(c.compute)
                Repeater {
                    model: c.rest(c.compute)
                    Label {
                        required property var modelData
                        Layout.fillWidth: true
                        text: c.cap(modelData.text)
                        wrapMode: Text.WordWrap
                    }
                }
                Label {
                    text: !c.cause ? "" : c.cause.area === "gpu" ? "Using the GPU"
                        : c.cause.area === "mem" ? "Using memory" : "Using the CPU"
                    color: t.faint; size: 11; weight: Font.Medium
                }
                Repeater {
                    model: !c.cause ? []
                        : c.cause.area === "gpu" ? (c.gpu.top || []).slice(0, 3).map(p => [p.name, p.busy.toFixed(0) + "%"])
                        : c.cause.area === "mem" ? c.cpu.top.slice().sort((a, b) => b.rss_mb - a.rss_mb).slice(0, 3).map(p => [p.name, t.size(p.rss_mb)])
                        : c.cpu.top.slice(0, 3).map(p => [p.name, p.cpu.toFixed(0) + "%"])
                    RowLayout {
                        id: pr
                        required property var modelData
                        Layout.fillWidth: true
                        Label { Layout.fillWidth: true; text: pr.modelData[0]; color: t.muted }
                        Label { text: pr.modelData[1]; color: t.muted; tabular: true }
                    }
                }
            }

            Rectangle {
                visible: c.ready
                Layout.fillWidth: true; Layout.topMargin: 22; Layout.bottomMargin: 10
                implicitHeight: 1; color: t.hair
            }

            // ---- network ---------------------------------------------------------
            Card {
                id: netRow
                visible: c.ready
                lvl: c.lvl(["net"])
                readonly property var inet: (c.net.checks || []).find(x => x.name === "internet")
                Head {
                    name: "Network"
                    lvl: netRow.lvl
                    unknown: !c.net.checks || c.net.checks.length === 0
                    summary: !c.net.checks || c.net.checks.length === 0 ? "checking…"
                        : !c.net.online ? "offline"
                        : c.net.iface + (netRow.inet && netRow.inet.rtt_ms ? "  ·  " + netRow.inet.rtt_ms.toFixed(0) + " ms" : "")
                    link: "recheck"
                    onLinkClicked: c.action("refresh", "")
                }
                Repeater {
                    model: c.rest(["net"])
                    Label { required property var modelData; Layout.fillWidth: true; text: c.cap(modelData.text); wrapMode: Text.WordWrap }
                }
                Pipeline { Layout.fillWidth: true; Layout.topMargin: 4; checks: c.net.checks || [] }
            }

            // ---- tailscale ---------------------------------------------------------
            Card {
                id: tsRow
                visible: c.ready
                Layout.topMargin: 4
                lvl: c.lvl(["tailscale"])
                readonly property bool running: c.ts.backend === "Running"
                Head {
                    name: "Tailscale"
                    lvl: tsRow.lvl
                    unknown: !c.ts.available
                    summary: !c.ts.available ? (c.ts.error || "unavailable")
                        : tsRow.running ? c.peers.filter(p => p.online).length + " of " + c.peers.length + " online"
                        : (c.ts.backend || "").toLowerCase()
                    link: !c.ts.available ? "" : tsRow.running ? "disconnect" : "connect"
                    onLinkClicked: c.action(tsRow.running ? "ts-down" : "ts-up", "")
                }
                Repeater {
                    model: c.rest(["tailscale"])
                    Label { required property var modelData; Layout.fillWidth: true; text: c.cap(modelData.text); wrapMode: Text.WordWrap }
                }
                Flow {
                    visible: c.peers.length > 0
                    Layout.fillWidth: true
                    spacing: 6
                    Repeater {
                        model: c.peers
                        Rectangle {
                            id: chip
                            required property var modelData
                            readonly property bool picked: c.selectedPeer === modelData.name
                            implicitWidth: cl.implicitWidth + 30
                            implicitHeight: 24
                            radius: 12
                            color: chip.modelData.exit_node ? Qt.alpha(t.main, 0.18)
                                : chipMouse.containsMouse || chip.picked ? "#33ffffff"
                                : chip.modelData.online ? "#1fffffff" : "#0affffff"
                            border.width: chip.modelData.exit_node || chip.picked ? 1 : 0
                            border.color: chip.modelData.exit_node ? Qt.alpha(t.main, 0.6) : "#55ffffff"
                            Rectangle {
                                x: 10; anchors.verticalCenter: parent.verticalCenter
                                width: 6; height: 6; radius: 3
                                color: !chip.modelData.online ? "transparent" : chip.modelData.exit_node ? t.main : t.good
                                border.width: chip.modelData.online ? 0 : 1
                                border.color: t.faint
                            }
                            Label {
                                id: cl
                                x: 22; anchors.verticalCenter: parent.verticalCenter
                                text: chip.modelData.name + (chip.modelData.exit_node ? "  ↗" : "")
                                size: 12
                                color: !chip.modelData.online ? t.faint : chip.modelData.exit_node ? t.main : t.text
                            }
                            MouseArea {
                                id: chipMouse
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: c.selectedPeer = chip.picked ? "" : chip.modelData.name
                            }
                        }
                    }
                }
                // details + actions for the clicked peer
                RowLayout {
                    visible: !!c.sel
                    Layout.fillWidth: true
                    Layout.topMargin: 2
                    spacing: 12
                    Label {
                        Layout.fillWidth: true
                        text: !c.sel ? "" : c.sel.ip + "  ·  " + (!c.sel.online ? "offline"
                            : c.sel.direct ? "direct" : "relay " + c.sel.relay)
                        color: t.muted; size: 12; tabular: true
                    }
                    Link {
                        visible: !!c.sel && c.sel.online
                        text: "ping"
                        onClicked: c.action("ts-ping", c.sel.name)
                    }
                    Link {
                        visible: !!c.sel && (c.sel.exit_node || (c.sel.exit_option && c.sel.online))
                        text: c.sel && c.sel.exit_node ? "stop exit" : "use as exit"
                        onClicked: c.action("ts-exit-node", c.sel.exit_node ? "" : c.sel.name)
                    }
                }
            }

            // ---- llm quota: hidden unless visord has a quota URL ---------------
            Card {
                id: qRow
                visible: c.ready && (c.quota.available || !!c.quota.error)
                Layout.topMargin: 4
                lvl: c.lvl(["quota"])
                Head {
                    name: "LLM quota"
                    lvl: qRow.lvl
                    unknown: !c.quota.available
                    summary: !c.quota.available ? c.quota.error
                        : c.quota.stale ? "stale  ·  " + c.ago(c.quota.updated)
                        : c.quotaSummary()
                }
                Repeater {
                    model: c.rest(["quota"])
                    Label { required property var modelData; Layout.fillWidth: true; text: c.cap(modelData.text); wrapMode: Text.WordWrap }
                }
                Repeater {
                    model: c.quota.accounts || []
                    ColumnLayout {
                        id: acct
                        required property var modelData
                        Layout.fillWidth: true
                        spacing: 5
                        Label {
                            text: acct.modelData.provider
                                + (acct.modelData.balance_usd !== undefined ? "  ·  $" + acct.modelData.balance_usd.toFixed(2) + " left" : "")
                            color: t.muted; size: 12
                        }
                        Repeater {
                            model: acct.modelData.windows || []
                            QuotaBar {
                                required property var modelData
                                win: modelData
                                limiting: acct.modelData.limiting === modelData.name
                                now: c.st.time
                            }
                        }
                    }
                }
            }

            // ---- last action output ------------------------------------------------
            Label {
                visible: c.result !== ""
                Layout.fillWidth: true
                Layout.topMargin: 12
                text: c.result
                wrapMode: Text.WrapAnywhere
                maximumLineCount: 4
                color: t.faint; size: 11
            }
        }
    }

    // One quota window: name, usage bar, and either reset time or $ left.
    component QuotaBar: RowLayout {
        id: qb
        property var win
        property bool limiting: false
        property int now: 0
        readonly property bool budget: win.limit_usd !== undefined
        readonly property real used: Math.max(0, Math.min(1, win.used))
        readonly property color tint: used >= 0.95 || win.status === "rejected" ? t.bad : used >= 0.8 ? t.warn : t.accent
        Layout.fillWidth: true
        spacing: 10
        Label {
            Layout.preferredWidth: 42
            text: qb.win.name
            color: qb.limiting ? t.text : t.muted
            weight: qb.limiting ? Font.DemiBold : Font.Normal
            size: 12; tabular: true
        }
        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 4
            radius: 2
            color: t.hair
            Rectangle {
                width: Math.max(qb.used > 0 ? 4 : 0, parent.width * qb.used)
                height: parent.height; radius: 2
                color: qb.tint
                Behavior on width { NumberAnimation { duration: 400; easing.type: Easing.OutCubic } }
            }
        }
        Label {
            // fits "100% · 23h 59m" and "$7.00 of $7" at the default text scale
            Layout.preferredWidth: implicitWidth
            Layout.minimumWidth: 120
            elide: Text.ElideNone
            horizontalAlignment: Text.AlignRight
            text: qb.budget ? "$" + qb.win.remaining_usd.toFixed(2) + " of $" + qb.win.limit_usd.toFixed(0)
                : Math.round(qb.used * 100) + "%  ·  " + qb.until(qb.win.resets_at - qb.now)
            color: qb.used >= 0.8 ? qb.tint : t.muted
            size: 12; tabular: true
        }
        function until(s) {
            if (s <= 0) return "now"
            const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60)
            return d > 0 ? d + "d " + h + "h" : h > 0 ? h + "h " + m + "m" : m + "m"
        }
    }

    // Tinted only when its area has a problem; otherwise invisible chrome.
    component Card: Rectangle {
        id: card
        property string lvl: ""
        default property alias content: inner.data
        readonly property color tint: lvl ? t.sev(lvl) : t.good
        Layout.fillWidth: true
        implicitHeight: inner.implicitHeight + 24
        radius: t.radius - 2
        color: lvl ? Qt.alpha(tint, 0.09) : "transparent"
        border.width: lvl ? 1 : 0
        border.color: Qt.alpha(tint, 0.3)
        ColumnLayout {
            id: inner
            anchors { left: parent.left; right: parent.right; top: parent.top; margins: 12 }
            spacing: 8
        }
    }

    component Head: RowLayout {
        id: h
        property string name
        property string summary
        property string lvl: ""
        property string link: ""
        property bool unknown: false   // no data: neutral dot, not green
        signal linkClicked
        Layout.fillWidth: true
        spacing: 10
        Rectangle { implicitWidth: 7; implicitHeight: 7; radius: 3.5; color: h.lvl ? t.sev(h.lvl) : h.unknown ? t.faint : t.good }
        Label { text: h.name; size: 14; weight: h.lvl ? Font.DemiBold : Font.Normal }
        Link {
            visible: h.link !== "" && hover.hovered
            text: h.link
            onClicked: h.linkClicked()
        }
        Item { Layout.fillWidth: true }
        Label { text: h.summary; color: h.lvl ? t.sev(h.lvl) : t.muted; size: 13; tabular: true }
        HoverHandler { id: hover }
    }

    component Link: Label {
        id: lk
        signal clicked
        size: 11
        weight: Font.Medium
        color: lm.containsMouse ? Qt.lighter(t.accent, 1.3) : t.accent
        MouseArea {
            id: lm
            anchors { fill: parent; margins: -4 }
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: lk.clicked()
        }
    }

    component Big: ColumnLayout {
        id: b
        property string label
        property string value
        property string unit
        property string note
        property color tint: t.text
        property real frac: 0
        Layout.fillWidth: true
        Layout.preferredWidth: 1
        spacing: 2
        Label { text: b.label; color: t.faint; size: 11; font.letterSpacing: 1 }
        Row {
            spacing: 2
            Label { id: num; text: b.value; color: b.tint; size: 30; weight: Font.Light; tabular: true }
            Label { text: b.unit; color: t.muted; size: 13; anchors.baseline: num.baseline }
        }
        Rectangle {
            Layout.preferredWidth: 60
            implicitHeight: 2
            color: t.hair
            Rectangle {
                width: parent.width * Math.min(1, Math.max(0, b.frac)); height: 2
                color: b.tint === t.text ? t.accent : b.tint
                Behavior on width { NumberAnimation { duration: 400; easing.type: Easing.OutCubic } }
            }
        }
        Label { Layout.topMargin: 4; Layout.fillWidth: true; text: b.note; color: t.muted; size: 11; tabular: true }
    }
}
