package ludo

import (
	"crypto/rand"
	"math/big"
)

// Safe Areas: coordinates where pawns cannot be killed
var SafeArea = [][2]float64{
	{6, 2},
	{12, 6},
	{8, 12},
	{2, 8},
	{8, 1},
	{13, 8},
	{6, 13},
	{1, 6},
}

// 57 board path coordinates for Green
var GreenPath = [][2]float64{
	{1, 6}, {2, 6}, {3, 6}, {4, 6}, {5, 6},
	{6, 5}, {6, 4}, {6, 3}, {6, 2}, {6, 1}, {6, 0},
	{7, 0},
	{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5},
	{9, 6}, {10, 6}, {11, 6}, {12, 6}, {13, 6}, {14, 6},
	{14, 7},
	{14, 8}, {13, 8}, {12, 8}, {11, 8}, {10, 8}, {9, 8},
	{8, 9}, {8, 10}, {8, 11}, {8, 12}, {8, 13}, {8, 14},
	{7, 14},
	{6, 14}, {6, 13}, {6, 12}, {6, 11}, {6, 10}, {6, 9},
	{5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	{0, 7},
	{1, 7}, {2, 7}, {3, 7}, {4, 7}, {5, 7}, {6, 7},
}

// 57 board path coordinates for Yellow
var YellowPath = [][2]float64{
	{8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5},
	{9, 6}, {10, 6}, {11, 6}, {12, 6}, {13, 6}, {14, 6},
	{14, 7},
	{14, 8}, {13, 8}, {12, 8}, {11, 8}, {10, 8}, {9, 8},
	{8, 9}, {8, 10}, {8, 11}, {8, 12}, {8, 13}, {8, 14},
	{7, 14},
	{6, 14}, {6, 13}, {6, 12}, {6, 11}, {6, 10}, {6, 9},
	{5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	{0, 7},
	{0, 6}, {1, 6}, {2, 6}, {3, 6}, {4, 6}, {5, 6},
	{6, 5}, {6, 4}, {6, 3}, {6, 2}, {6, 1}, {6, 0},
	{7, 0},
	{7, 1}, {7, 2}, {7, 3}, {7, 4}, {7, 5}, {7, 6},
}

// 57 board path coordinates for Blue
var BluePath = [][2]float64{
	{13, 8}, {12, 8}, {11, 8}, {10, 8}, {9, 8},
	{8, 9}, {8, 10}, {8, 11}, {8, 12}, {8, 13}, {8, 14},
	{7, 14},
	{6, 14}, {6, 13}, {6, 12}, {6, 11}, {6, 10}, {6, 9},
	{5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	{0, 7},
	{0, 6}, {1, 6}, {2, 6}, {3, 6}, {4, 6}, {5, 6},
	{6, 5}, {6, 4}, {6, 3}, {6, 2}, {6, 1}, {6, 0},
	{7, 0},
	{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5},
	{9, 6}, {10, 6}, {11, 6}, {12, 6}, {13, 6}, {14, 6},
	{14, 7},
	{13, 7}, {12, 7}, {11, 7}, {10, 7}, {9, 7}, {8, 7},
}

// 57 board path coordinates for Red
var RedPath = [][2]float64{
	{6, 13}, {6, 12}, {6, 11}, {6, 10}, {6, 9},
	{5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	{0, 7},
	{0, 6}, {1, 6}, {2, 6}, {3, 6}, {4, 6}, {5, 6},
	{6, 5}, {6, 4}, {6, 3}, {6, 2}, {6, 1}, {6, 0},
	{7, 0},
	{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5},
	{9, 6}, {10, 6}, {11, 6}, {12, 6}, {13, 6}, {14, 6},
	{14, 7},
	{14, 8}, {13, 8}, {12, 8}, {11, 8}, {10, 8}, {9, 8},
	{8, 9}, {8, 10}, {8, 11}, {8, 12}, {8, 13}, {8, 14},
	{7, 14},
	{7, 13}, {7, 12}, {7, 11}, {7, 10}, {7, 9}, {7, 8},
}

func PathForColor(c LudoColor) [][2]float64 {
	switch c {
	case ColorGreen:
		return GreenPath
	case ColorYellow:
		return YellowPath
	case ColorBlue:
		return BluePath
	case ColorRed:
		return RedPath
	default:
		return GreenPath
	}
}

func RollDice() int {
	n, err := rand.Int(rand.Reader, big.NewInt(6))
	if err != nil {
		return 1
	}
	return int(n.Int64()) + 1
}

func IsSafeCoord(c [2]float64) bool {
	for _, s := range SafeArea {
		if s[0] == c[0] && s[1] == c[1] {
			return true
		}
	}
	return false
}

// MovablePawns calculates which pawn indices (0-3) can move with the given roll.
func MovablePawns(pawns [4]PawnState, diceResult int) []int {
	movable := make([]int, 0, 4)
	for i, p := range pawns {
		if p.Step == -1 {
			if diceResult == 6 {
				movable = append(movable, i)
			}
		} else {
			if p.Step+diceResult <= 56 {
				movable = append(movable, i)
			}
		}
	}
	return movable
}

// CalculateDestinationStep returns destination step in path (0 to 56)
func CalculateDestinationStep(pawnStep int, diceResult int) int {
	if pawnStep == -1 {
		return 0
	}
	return pawnStep + diceResult
}

// CheckKill checks if moving pawn to destStep captures an opponent pawn.
func CheckKill(moverColor LudoColor, destStep int, otherPawns map[LudoColor][4]PawnState) (bool, LudoColor, int) {
	if destStep < 0 || destStep > 50 {
		// Only outer track (0 to 50) is subject to kills
		return false, 0, -1
	}

	moverPath := PathForColor(moverColor)
	destCoord := moverPath[destStep]

	if IsSafeCoord(destCoord) {
		return false, 0, -1
	}

	for enemyColor, pawns := range otherPawns {
		if enemyColor == moverColor {
			continue
		}
		enemyPath := PathForColor(enemyColor)
		for _, ep := range pawns {
			if ep.Step >= 0 && ep.Step <= 50 {
				eCoord := enemyPath[ep.Step]
				if eCoord[0] == destCoord[0] && eCoord[1] == destCoord[1] {
					return true, enemyColor, ep.Index
				}
			}
		}
	}

	return false, 0, -1
}

func CheckAllPawnsHome(pawns [4]PawnState) bool {
	for _, p := range pawns {
		if p.Step != 56 {
			return false
		}
	}
	return true
}
