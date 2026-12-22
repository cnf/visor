package collect

import (
	"path/filepath"

	"visor/internal/state"
)

func Power() state.Power {
	var s state.Power
	sups, _ := filepath.Glob(sys("class/power_supply/*"))
	for _, d := range sups {
		switch readStr(d + "/type") {
		case "Mains":
			if v, _ := readInt(d + "/online"); v == 1 {
				s.OnAC = true
			}
		case "Battery":
			if readStr(d+"/scope") == "Device" { // mouse/headset batteries
				continue
			}
			s.HasBattery = true
			s.BatteryPct, _ = readInt(d + "/capacity")
			s.BatStatus = readStr(d + "/status")
			if v, ok := readInt(d + "/power_now"); ok {
				s.DrawW = float64(v) / 1e6
			} else if c, ok := readInt(d + "/current_now"); ok {
				v, _ := readInt(d + "/voltage_now")
				s.DrawW = float64(c) * float64(v) / 1e12
			}
		}
	}
	if s.OnAC {
		s.DrawW = 0
	}
	return s
}
