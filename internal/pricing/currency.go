package pricing

import "math"

// CreditsPerCNY is the platform-wide exchange rate between the internal credit
// accounting unit and CNY: 1 yuan = 100,000 credits (1 credit = 0.00001 yuan).
// All three billing modes share this rate so that API pay-as-you-go pricing
// (CNY per million tokens), recharges and subscription credits reconcile on one ledger.
const CreditsPerCNY = int64(100_000)

// MicroCreditsFromCNY converts a CNY amount into micro credits (1 credit = 10^6 micro).
func MicroCreditsFromCNY(cny float64) int64 {
	return int64(math.Round(cny * float64(CreditsPerCNY) * float64(MicroCredit)))
}

// CNYFromMicroCredits converts micro credits back into a CNY amount.
func CNYFromMicroCredits(microCredits int64) float64 {
	return float64(microCredits) / float64(MicroCredit) / float64(CreditsPerCNY)
}

// CNYPerMillionTokens converts a model price expressed as micro credits per
// million tokens into the product-facing "CNY per million tokens" unit.
func CNYPerMillionTokens(microCreditsPerMillion int64) float64 {
	return CNYFromMicroCredits(microCreditsPerMillion)
}

// CNYFromMicro converts micro yuan (1e-6 CNY) into a CNY amount.
func CNYFromMicro(microYuan int64) float64 {
	return float64(microYuan) / 1_000_000
}
