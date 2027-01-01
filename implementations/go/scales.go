package yomi

import "math"

// Conversions between priority and the scores of other formats. See SPEC.md section 10.1.

const maxAnthyFrequency = 100000

func clampPriority(value float64) int { return int(max(-1000, min(1000, math.Round(value)))) }

func mozcCostToPriority(cost int) int     { return clampPriority(float64(9000-cost) / 10) }
func priorityToMozcCost(priority int) int { return max(0, min(20000, 9000-priority*10)) }

func anthyFrequencyToPriority(frequency float64) int {
	return clampPriority((math.Log10(frequency+1) - 2) * 100)
}

func priorityToAnthyFrequency(priority int) float64 {
	return math.Round(math.Pow(10, float64(priority)/100+2) - 1)
}

func skkRankToPriority(rank int) int { return -rank }
