package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/emergency"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

func ptr[T any](v T) *T { return &v }

// fields devuelve el detalle por campo de un error de validación (falla si no lo es).
func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var he *httpx.Error
	if !errors.As(err, &he) || he.Code != httpx.CodeValidation {
		t.Fatalf("se esperaba un error de validación, se obtuvo %v", err)
	}
	return he.Fields
}

func TestDecimalValidation(t *testing.T) {
	tests := []struct {
		raw     string
		n       num
		want    string
		wantErr string
	}{
		{"1500", num{label: "el monto", sign: positive}, "1500", ""},
		{" 1 500,25 ", num{label: "el monto", sign: positive, maxDecimals: 2}, "1500.25", ""},
		{"0", num{label: "la comisión", sign: nonNegative}, "0", ""},
		{"", num{label: "el monto"}, "", "Ingresá el monto"},
		{"1.500,25", num{label: "el monto"}, "", "Monto no es un número válido"}, // miles ambiguos
		{"12.345", num{label: "el monto", maxDecimals: 2}, "", "Monto no es un número válido"},
		{"abc", num{label: "la cantidad"}, "", "Cantidad no es un número válido"},
		{"0", num{label: "el precio", sign: positive}, "", "Precio tiene que ser mayor a 0"},
		{"-1", num{label: "la comisión", sign: nonNegative}, "", "Comisión no puede ser negativo"},
	}
	for _, tt := range tests {
		v := newValidator()
		got := v.decimal("f", tt.raw, tt.n)
		if tt.wantErr != "" {
			if v.fields["f"] != tt.wantErr {
				t.Errorf("%q: error %q, se esperaba %q", tt.raw, v.fields["f"], tt.wantErr)
			}
			continue
		}
		if !v.ok() || !got.Equal(decimal.RequireFromString(tt.want)) {
			t.Errorf("%q = %s (%v)", tt.raw, got, v.fields)
		}
	}
}

func TestOperationValidation(t *testing.T) {
	valid := operationInput{
		Date: "2026-11-27", AssetID: "8f14e45f-ceea-467f-a0e6-3f1e0b6e6a01", Side: "BUY",
		Quantity: "10", Price: "25,5", Currency: "USD", Broker: ptr("  "), Note: ptr(" compra mensual "),
	}
	d, err := valid.validate()
	if err != nil {
		t.Fatal(err)
	}
	if !d.commission.IsZero() || d.fxType != store.FxType(market.MEP) || d.fxRate.Valid {
		t.Errorf("defaults: comisión 0, MEP y TC a resolver por fecha: %+v", d)
	}
	if d.broker != nil || *d.note != "compra mensual" {
		t.Errorf("textos opcionales: broker=%v note=%q", d.broker, *d.note)
	}

	bad := operationInput{Date: "27/11/2026", Side: "HOLD", Quantity: "0", Price: "x", Currency: "EUR", FxType: "BLUE", FxRate: "-1"}
	f := fields(t, func() error { _, err := bad.validate(); return err }())
	for _, key := range []string{"date", "assetId", "side", "quantity", "price", "currency", "fxType", "fxRate"} {
		if f[key] == "" {
			t.Errorf("falta el error de %s: %v", key, f)
		}
	}
}

func TestAssetValidation(t *testing.T) {
	cedear := assetInput{Symbol: " spy ", Name: "S&P 500", Type: "CEDEAR", Market: "US", UnderlyingSymbol: ptr("spy"), CedearRatio: "20"}
	p, err := cedear.validate()
	if err != nil {
		t.Fatal(err)
	}
	if p.Symbol != "SPY" || *p.UnderlyingSymbol != "SPY" || p.Market != store.Market(market.ExchangeBYMA) {
		t.Errorf("un CEDEAR se normaliza y siempre es BYMA: %+v", p)
	}

	crypto := assetInput{Symbol: "BTC", Name: "Bitcoin", Type: "CRYPTO", CoingeckoID: ptr(" Bitcoin ")}
	if p, err := crypto.validate(); err != nil || *p.CoingeckoID != "bitcoin" || p.Market != store.Market(market.ExchangeCrypto) {
		t.Errorf("cripto: %+v %v", p, err)
	}

	tests := []struct {
		name  string
		in    assetInput
		field string
	}{
		{"CEDEAR sin subyacente ni ratio", assetInput{Symbol: "SPY", Name: "x", Type: "CEDEAR"}, "underlyingSymbol"},
		{"CEDEAR sin ratio", assetInput{Symbol: "SPY", Name: "x", Type: "CEDEAR", UnderlyingSymbol: ptr("SPY")}, "cedearRatio"},
		{"cripto sin id de CoinGecko", assetInput{Symbol: "BTC", Name: "x", Type: "CRYPTO"}, "coingeckoId"},
		{"acción sin mercado", assetInput{Symbol: "GGAL", Name: "x", Type: "STOCK"}, "market"},
		{"ticker inválido", assetInput{Symbol: "S P Y", Name: "x", Type: "ETF", Market: "US"}, "symbol"},
		{"color inválido", assetInput{Symbol: "QQQ", Name: "x", Type: "ETF", Market: "US", Color: ptr("rojo")}, "color"},
		{"sin nombre", assetInput{Symbol: "QQQ", Type: "ETF", Market: "US"}, "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.in.validate()
			if f := fields(t, err); f[tt.field] == "" {
				t.Errorf("falta el error de %s: %v", tt.field, f)
			}
		})
	}
}

func TestTargetsValidation(t *testing.T) {
	a, b := "8f14e45f-ceea-467f-a0e6-3f1e0b6e6a01", "8f14e45f-ceea-467f-a0e6-3f1e0b6e6a02"

	out, err := validateTargets([]targetInput{{AssetID: a, TargetPct: "60"}, {AssetID: b, TargetPct: "40"}})
	if err != nil || len(out) != 2 {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if out, err := validateTargets([]targetInput{{AssetID: a, TargetPct: "100"}, {AssetID: b, TargetPct: "0"}}); err != nil || len(out) != 1 {
		t.Errorf("los objetivos en 0 no se guardan: %v %v", out, err)
	}
	if _, err := validateTargets(nil); err != nil {
		t.Errorf("vaciar la distribución es válido: %v", err)
	}

	f := fields(t, func() error {
		_, err := validateTargets([]targetInput{{AssetID: a, TargetPct: "60"}, {AssetID: b, TargetPct: "30"}})
		return err
	}())
	if !strings.Contains(f["targets"], "hoy suman 90.00%") {
		t.Errorf("mensaje = %q", f["targets"])
	}
	f = fields(t, func() error {
		_, err := validateTargets([]targetInput{{AssetID: a, TargetPct: "50"}, {AssetID: a, TargetPct: "50"}})
		return err
	}())
	if f["targets.1.assetId"] == "" {
		t.Errorf("activo repetido: %v", f)
	}
}

func TestRuleValidation(t *testing.T) {
	if _, err := (ruleInput{SpendPct: "60", InvestPct: "25", EmergencyPct: "15"}).validate(); err != nil {
		t.Fatal(err)
	}
	f := fields(t, func() error {
		_, err := ruleInput{SpendPct: "33.33", InvestPct: "33.33", EmergencyPct: "33.33"}.validate()
		return err
	}())
	if f["spendPct"] != "Las tres partes tienen que sumar 100%" {
		t.Errorf("tiene que sumar exacto (la base lo exige con un CHECK): %v", f)
	}
}

func validProjection() ProjectionInputs {
	return ProjectionInputs{
		InitialUSD: decimal.NewFromInt(1000), MonthlyContributionUSD: decimal.Zero,
		GrowthMode: "pct", GrowthValue: decimal.Zero, Years: 10, CryptoScenario: "base",
		InflationPct: decimal.Zero, WithdrawalRatePct: decimal.NewFromInt(4),
		Assets: []projectionAssetInput{{Symbol: "SPY", WeightPct: decimal.NewFromInt(100), ExpectedReturnPct: decimal.NewFromInt(7)}},
	}
}

func TestProjectionValidation(t *testing.T) {
	if err := validProjection().validate(); err != nil {
		t.Fatal(err)
	}
	in := validProjection()
	in.Years, in.CryptoScenario, in.WithdrawalRatePct, in.Assets = 0, "lunar", decimal.Zero, nil
	f := fields(t, in.validate())
	for _, key := range []string{"years", "cryptoScenario", "withdrawalRatePct", "assets"} {
		if f[key] == "" {
			t.Errorf("falta el error de %s: %v", key, f)
		}
	}
}

func TestSimulateEndpoint(t *testing.T) {
	a := &API{now: time.Now}
	body, _ := json.Marshal(validProjection())
	// Los números también pueden llegar como texto.
	body = []byte(strings.Replace(string(body), `"initialUsd":"1000"`, `"initialUsd":1000`, 1))

	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/v1/projections/simulate", strings.NewReader(string(body)))
	httpx.HandlerFunc(a.simulate).ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var res projectionResultDTO
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if res.Final.Value != "1967.15" || len(res.Years) != 10 {
		t.Errorf("1000 al 7 %% por 10 años = %s (%d años)", res.Final.Value, len(res.Years))
	}
}

func TestEveryRouteIsRegistered(t *testing.T) {
	mux := http.NewServeMux()
	(&API{}).Routes(mux) // si dos rutas chocan, ServeMux hace panic acá

	for _, route := range []string{
		"GET /v1/portfolio", "POST /v1/operations", "PUT /v1/operations/x", "DELETE /v1/assets/x",
		"PUT /v1/targets", "GET /v1/budget", "PATCH /v1/budget/categories/x/archive",
		"GET /v1/emergency", "POST /v1/projections/simulate", "PATCH /v1/settings", "POST /v1/assistant/chat",
	} {
		method, path, _ := strings.Cut(route, " ")
		_, pattern := mux.Handler(httptest.NewRequest(method, path, nil))
		if pattern == "" {
			t.Errorf("sin handler para %s", route)
		}
	}
}

func TestInvalidIDIsNotFound(t *testing.T) {
	a := &API{}
	mux := http.NewServeMux()
	a.Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/operations/no-es-un-uuid", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("un ID mal formado responde 404 sin tocar la base: %d", rec.Code)
	}
}

func TestRenderContext(t *testing.T) {
	mep := "1200.00"
	p := &portfolio{
		DTO: PortfolioDTO{
			Fx: FxDTO{MEP: &mep},
			Totals: TotalsDTO{
				ValueUSD: "1500", ValueARS: ptr("1800000"), NetContributedUSD: "1200", TotalGainUSD: "300",
				TotalGainPct: "25", DayChangeUSD: "15", DayChangePct: "1.01",
			},
			DriftThresholdPts: "5.00",
			Holdings: []HoldingDTO{{
				ID: "spy", Symbol: "SPY", Type: "CEDEAR", Quantity: "50", ValueUSD: "1500", AvgCostUSD: "24",
				UnrealizedUSD: "300", UnrealizedPct: "25", CurrentPct: "100", TargetPct: "60", Alert: true,
				Quote: &quoteInfo{Stale: true}, PriceUSD: ptr("30"),
			}},
		},
		Assets: map[string]store.Asset{"spy": {UnderlyingSymbol: ptr("SPY")}},
	}
	b := &budgetResult{
		DTO: BudgetDTO{
			Month: calendar.MustMonth("2026-11"),
			Summary: summaryDTO{
				Income: M2{ARS: "2000000", USD: "1666.67"}, Expense: M2{ARS: "800000", USD: "666.67"}, SavingsRate: "60",
			},
			Split:   splitDTO{Invest: M2{ARS: "500000", USD: "416.67"}, Emergency: M2{ARS: "300000", USD: "250"}, Prioritized: true},
			Rule:    ruleDTO{SpendPct: "60", InvestPct: "25", EmergencyPct: "15"},
			Average: averageDTO{AvgUSD: "700", Months: []calendar.Month{calendar.MustMonth("2026-10")}, Window: 6},
		},
		Ctx: &budgetContext{emergency: emergency.Compute(decimal.NewFromInt(1500), decimal.NewFromInt(700), 6)},
	}
	docs := []market.AssetDocs{{
		Symbol: "SPY", Profile: &market.CompanyProfile{Name: "SPDR S&P 500"},
		News: []market.NewsItem{{Headline: "Récord", Source: "Reuters", URL: "https://x", Datetime: time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)}},
	}}

	text := renderContext("2026-11-27", p, b, "Moderado", "Largo plazo", docs)
	for _, want := range []string{
		`<contexto fecha="2026-11-27">`,
		"MEP $ 1.200 · CCL s/d",
		"- Valor total: US$ 1.500,00 (≈ $ 1.800.000)",
		"- SPY (CEDEAR, subyacente SPY): 50,0000 u.",
		"⚠ desvío mayor al umbral (precio desactualizado)",
		"Regla de reparto 60/25/15 → este mes: invertir $ 500.000 (US$ 416,67), colchón $ 300.000 (colchón priorizado)",
		"Reparto matemático sugerido del aporte",
		"Saldo US$ 1.500,00 de objetivo US$ 4.200,00 (36 %), cubre 2,1 meses",
		"### SPY — SPDR S&P 500",
		"- [2026-11-26] Récord (Reuters) https://x",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en el contexto:\n%s", want, text)
		}
	}
	if !strings.HasSuffix(text, "</contexto>") {
		t.Error("el contexto tiene que cerrar el bloque")
	}
}
