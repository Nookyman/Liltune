package player

import "liltune/internal/model"

// ModeNames maps playback modes to their Chinese display labels.
var ModeNames = map[model.Mode]string{
	model.ModeSequential: "顺序播放",
	model.ModeShuffle:    "随机播放",
	model.ModeLoop:       "列表循环",
	model.ModeLoopOne:    "单曲循环",
}

// AllModes lists the modes in the F2 shortcut order.
var AllModes = []model.Mode{
	model.ModeLoop,
	model.ModeShuffle,
	model.ModeSequential,
	model.ModeLoopOne,
}

// ModeName returns the display label for a mode (falling back to the raw value).
func ModeName(m model.Mode) string {
	if s, ok := ModeNames[m]; ok {
		return s
	}
	return string(m)
}

func NextMode(current model.Mode) model.Mode {
	for i, m := range AllModes {
		if m == current {
			return AllModes[(i+1)%len(AllModes)]
		}
	}
	return AllModes[0]
}
