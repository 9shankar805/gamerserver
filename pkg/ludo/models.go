package ludo

type LudoColor int

const (
	ColorGreen LudoColor = iota
	ColorYellow
	ColorBlue
	ColorRed
)

func (c LudoColor) String() string {
	switch c {
	case ColorGreen:
		return "green"
	case ColorYellow:
		return "yellow"
	case ColorBlue:
		return "blue"
	case ColorRed:
		return "red"
	default:
		return "unknown"
	}
}

type LudoGameState int

const (
	StateThrowDice LudoGameState = iota
	StatePickPawn
	StateMoving
	StateFinish
)

type PawnState struct {
	Index int `json:"index"` // 0 to 3
	Step  int `json:"step"`  // -1 = base/yard, 0-50 = outer track, 51-56 = home run (56 = home)
}

type Coord [2]float64

type StakeLevel int

const (
	StakeFree StakeLevel = iota
	StakeBronze
	StakeSilver
	StakeGold
	StakePlatinum
)

func (s StakeLevel) EntryFee() int {
	switch s {
	case StakeFree:
		return 0
	case StakeBronze:
		return 50
	case StakeSilver:
		return 200
	case StakeGold:
		return 500
	case StakePlatinum:
		return 2000
	default:
		return 0
	}
}

func (s StakeLevel) Label() string {
	switch s {
	case StakeFree:
		return "Free"
	case StakeBronze:
		return "Bronze"
	case StakeSilver:
		return "Silver"
	case StakeGold:
		return "Gold"
	case StakePlatinum:
		return "Platinum"
	default:
		return "Unknown"
	}
}
