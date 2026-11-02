package player

import "netease/internal/model"

// ModeNames maps playback modes to their Chinese display labels.
var ModeNames = map[model.Mode]string{
	model.ModeSequential: "顺序播放",
	model.ModeShuffle:    "随机播放",
	model.ModeLoop:       "列表循环",
	model.ModeLoopOne:    "单曲循环",
}

// AllModes lists the modes in the web player's cycle order.
var AllModes = []model.Mode{
	model.ModeLoop,
	model.ModeLoopOne,
	model.ModeShuffle,
	model.ModeSequential,
}

// ModeName returns the display label for a mode (falling back to the raw value).
func ModeName(m model.Mode) string {
	if s, ok := ModeNames[m]; ok {
		return s
	}
	return string(m)
}
