package ludo

type LudoBotAI struct{}

func SelectBestPawn(
	myColor LudoColor,
	pawns [4]PawnState,
	diceResult int,
	movableIndices []int,
	otherPawns map[LudoColor][4]PawnState,
) int {
	if len(movableIndices) == 0 {
		return -1
	}
	if len(movableIndices) == 1 {
		return movableIndices[0]
	}

	bestIndex := movableIndices[0]
	bestScore := -1000

	myPath := PathForColor(myColor)

	for _, idx := range movableIndices {
		pawn := pawns[idx]
		destStep := CalculateDestinationStep(pawn.Step, diceResult)
		score := 0

		// 1. Kill opponent pawn (High priority)
		kill, _, _ := CheckKill(myColor, destStep, otherPawns)
		if kill {
			score += 100
		}

		// 2. Reach home (step 56)
		if destStep == 56 {
			score += 85
		}

		// 3. Move pawn out from yard/base on 6
		if pawn.Step == -1 && destStep == 0 {
			score += 65
		}

		// 4. Land on safe spot
		if destStep >= 0 && destStep <= 50 {
			coord := myPath[destStep]
			if IsSafeCoord(coord) {
				score += 40
			}
		}

		// 5. Escape danger if currently on unsafe spot with enemies within 6 steps behind
		if pawn.Step >= 0 && pawn.Step <= 50 {
			currCoord := myPath[pawn.Step]
			if !IsSafeCoord(currCoord) {
				score += 25
			}
		}

		// 6. Enter home corridor (step 51 to 55)
		if destStep >= 51 && destStep < 56 {
			score += 30
		}

		// 7. General progress towards finish
		score += destStep

		if score > bestScore {
			bestScore = score
			bestIndex = idx
		}
	}

	return bestIndex
}
