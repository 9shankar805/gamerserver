package ludo

import (
	"testing"
)

func TestLudoDice(t *testing.T) {
	for i := 0; i < 100; i++ {
		d := RollDice()
		if d < 1 || d > 6 {
			t.Fatalf("dice out of range: %d", d)
		}
	}
}

func TestMovablePawns(t *testing.T) {
	pawns := [4]PawnState{
		{Index: 0, Step: -1}, // In yard
		{Index: 1, Step: 0},  // On track
		{Index: 2, Step: 54}, // In home column
		{Index: 3, Step: 56}, // Finished home
	}

	// Roll 6: can bring out pawn 0, move pawn 1, pawn 2 cannot (54+6 > 56), pawn 3 cannot (finished)
	movable6 := MovablePawns(pawns, 6)
	if len(movable6) != 2 || movable6[0] != 0 || movable6[1] != 1 {
		t.Fatalf("expected movable pawns [0, 1] on roll 6, got %v", movable6)
	}

	// Roll 2: pawn 0 cannot move (needs 6), pawn 1 can move, pawn 2 can reach 56 (54+2=56), pawn 3 cannot
	movable2 := MovablePawns(pawns, 2)
	if len(movable2) != 2 || movable2[0] != 1 || movable2[1] != 2 {
		t.Fatalf("expected movable pawns [1, 2] on roll 2, got %v", movable2)
	}
}

func TestKillLogic(t *testing.T) {
	// Green pawn moves to step 13 on Green path: {8, 1}
	// Yellow starting square is {8, 1} which is a SAFE square!
	otherPawns := map[LudoColor][4]PawnState{
		ColorYellow: {
			{Index: 0, Step: 0}, // Yellow at step 0 = {8, 1} (safe!)
		},
	}

	// Moving to safe square: kill should be false
	killed, _, _ := CheckKill(ColorGreen, 13, otherPawns)
	if killed {
		t.Fatalf("expected NO kill on safe square {8, 1}")
	}

	// Now place yellow at an unsafe square: Green step 2 is {3, 6} (unsafe).
	destCoord := GreenPath[2]
	yellowStep := -1
	for i, c := range YellowPath {
		if c[0] == destCoord[0] && c[1] == destCoord[1] {
			yellowStep = i
			break
		}
	}
	if yellowStep == -1 {
		t.Fatalf("could not find matching yellow coordinate")
	}

	otherPawnsUnsafe := map[LudoColor][4]PawnState{
		ColorYellow: {
			{Index: 1, Step: yellowStep},
		},
	}
	killedUnsafe, enemyColor, enemyIdx := CheckKill(ColorGreen, 2, otherPawnsUnsafe)
	if !killedUnsafe || enemyColor != ColorYellow || enemyIdx != 1 {
		t.Fatalf("expected kill on unsafe square %v, got killed=%v, enemy=%v, idx=%d", destCoord, killedUnsafe, enemyColor, enemyIdx)
	}
}

func TestWinCheck(t *testing.T) {
	notWon := [4]PawnState{
		{Index: 0, Step: 56},
		{Index: 1, Step: 56},
		{Index: 2, Step: 56},
		{Index: 3, Step: 55},
	}
	if CheckAllPawnsHome(notWon) {
		t.Fatalf("expected false for 3 pawns home")
	}

	allWon := [4]PawnState{
		{Index: 0, Step: 56},
		{Index: 1, Step: 56},
		{Index: 2, Step: 56},
		{Index: 3, Step: 56},
	}
	if !CheckAllPawnsHome(allWon) {
		t.Fatalf("expected true when all 4 pawns home")
	}
}
