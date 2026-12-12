package gamification

const LevelStep = 500

type LevelInfo struct {
	Level         int `json:"level"`
	XPIntoLevel   int `json:"xpIntoLevel"`
	NextLevelAt   int `json:"nextLevelAt"`
	XPToNextLevel int `json:"xpToNextLevel"`
}

func LevelFor(points int) LevelInfo {
	if points < 0 {
		points = 0
	}
	level := points/LevelStep + 1
	next := level * LevelStep
	return LevelInfo{
		Level:         level,
		XPIntoLevel:   points % LevelStep,
		NextLevelAt:   next,
		XPToNextLevel: next - points,
	}
}
