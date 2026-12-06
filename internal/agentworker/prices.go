package agentworker

// Pricing bases (MODEL_PRICING_BASIS). They label telemetry only: the
// budget figure cost_usd is the same list-price estimate under either.
const (
	PricingBasisToken        = "token"
	PricingBasisSubscription = "subscription"
	// PriceSourceDefault is the price source when MODEL_PRICE_SOURCE is unset.
	PriceSourceDefault = "env"
)

// Prices are list prices in USD per million tokens for one model.
type Prices struct {
	InputUSDPerMTok  float64
	OutputUSDPerMTok float64
	// Source names where the prices come from (MODEL_PRICE_SOURCE, e.g. a
	// dated list-price version). Telemetry only; "" reads as
	// PriceSourceDefault.
	Source string
	// Basis is PricingBasisToken or PricingBasisSubscription; "" is token.
	// Telemetry only.
	Basis string
}

func (p Prices) Cost(u ChatUsage) float64 {
	if u.PromptTokens < 0 || u.CompletionTokens < 0 {
		return 0
	}
	return (float64(u.PromptTokens)*p.InputUSDPerMTok + float64(u.CompletionTokens)*p.OutputUSDPerMTok) / 1_000_000
}

// source is the price source label of telemetry.
func (p Prices) source() string {
	if p.Source == "" {
		return PriceSourceDefault
	}
	return p.Source
}
