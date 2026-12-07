package pricing

import "math"

// CNY amounts are stored as micro yuan (1 CNY = 1e6 micro yuan); credit
// coefficients as coeff x 1e6. Credits are never exchanged at a fixed CNY
// rate: the implied CNY-per-credit ratio is decided per model by its CNY
// price and deduction coefficients.

func MicroYuanFromCNY(cny float64) int64 {
	return int64(math.Round(cny * 1_000_000))
}

func CNYFromMicroYuan(microYuan int64) float64 {
	return float64(microYuan) / 1_000_000
}

func CoeffMicroFromFloat(coeff float64) int64 {
	return int64(math.Round(coeff * 1_000_000))
}

func CoeffFromMicro(micro int64) float64 {
	return float64(micro) / 1_000_000
}
