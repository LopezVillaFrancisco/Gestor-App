package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/investments"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/market"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/money"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/store"
)

// ───────────────────────── Operaciones ─────────────────────────

// OperationDTO es una operación para la tabla.
type OperationDTO struct {
	ID         string        `json:"id"`
	Date       calendar.Date `json:"date"`
	AssetID    string        `json:"assetId"`
	Symbol     string        `json:"symbol"`
	Side       string        `json:"side"`
	Quantity   string        `json:"quantity"`
	Price      string        `json:"price"`
	Currency   string        `json:"currency"`
	Commission string        `json:"commission"`
	FxRate     string        `json:"fxRate"`
	FxType     string        `json:"fxType"`
	Broker     *string       `json:"broker"`
	Note       *string       `json:"note"`
	// TotalUSD es el total con comisión (sumada en compras, restada en ventas).
	TotalUSD string `json:"totalUsd"`
}

func (a *API) listOperations(w http.ResponseWriter, r *http.Request) error {
	var filter uuid.NullUUID
	if raw := r.URL.Query().Get("assetId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.BadRequest("assetId inválido.")
		}
		filter = uuid.NullUUID{UUID: id, Valid: true}
	}
	rows, err := a.q.ListOperationsDetailed(r.Context(), filter)
	if err != nil {
		return err
	}
	out := make([]OperationDTO, len(rows))
	for i, o := range rows {
		gross := o.Quantity.Mul(o.Price)
		total := gross.Add(o.Commission)
		if o.Side == store.Side(investments.Sell) {
			total = gross.Sub(o.Commission)
		}
		out[i] = OperationDTO{
			ID: o.ID.String(), Date: calendar.DateOf(o.Date), AssetID: o.AssetID.String(), Symbol: o.Symbol,
			Side: string(o.Side), Quantity: ser(o.Quantity, 10), Price: ser(o.Price, 10),
			Currency: string(o.Currency), Commission: ser(o.Commission, 4), FxRate: ser(o.FxRate, 6),
			FxType: string(o.FxType), Broker: o.BrokerName, Note: o.Note,
			TotalUSD: ser(money.ToUSD(total, money.Currency(o.Currency), o.FxRate), 4),
		}
	}
	return httpx.JSON(w, http.StatusOK, out)
}

// operationInput es el body de alta y edición. Los números llegan como texto, tal cual los
// escribió el usuario.
type operationInput struct {
	Date       string `json:"date"`
	AssetID    string `json:"assetId"`
	Side       string `json:"side"`
	Quantity   string `json:"quantity"`
	Price      string `json:"price"`
	Currency   string `json:"currency"`
	Commission string `json:"commission"`
	// FxRate vacío: el servidor usa la cotización de esa fecha.
	FxRate string  `json:"fxRate"`
	FxType string  `json:"fxType"`
	Broker *string `json:"broker"`
	Note   *string `json:"note"`
}

type operationData struct {
	date       calendar.Date
	assetID    uuid.UUID
	side       store.Side
	quantity   decimal.Decimal
	price      decimal.Decimal
	currency   store.Currency
	commission decimal.Decimal
	fxRate     decimal.NullDecimal
	fxType     store.FxType
	broker     *string
	note       *string
}

func (in operationInput) validate() (operationData, error) {
	v := newValidator()
	if strings.TrimSpace(in.Commission) == "" {
		in.Commission = "0"
	}
	if in.FxType == "" {
		in.FxType = string(store.FxType(market.MEP))
	}
	d := operationData{
		date:       v.date("date", in.Date),
		assetID:    v.id("assetId", in.AssetID, "Elegí un activo"),
		side:       oneOf(v, "side", store.Side(in.Side), "Elegí compra o venta", store.Side(investments.Buy), store.Side(investments.Sell)),
		quantity:   v.decimal("quantity", in.Quantity, num{label: "la cantidad", sign: positive}),
		price:      v.decimal("price", in.Price, num{label: "el precio", sign: positive}),
		currency:   oneOf(v, "currency", store.Currency(in.Currency), "Elegí la moneda", store.Currency(money.ARS), store.Currency(money.USD)),
		commission: v.decimal("commission", in.Commission, num{label: "la comisión", sign: nonNegative, maxDecimals: 4}),
		fxRate:     v.optionalDecimal("fxRate", in.FxRate, num{label: "el tipo de cambio", sign: positive, maxDecimals: 6}),
		fxType:     oneOf(v, "fxType", store.FxType(in.FxType), "Tipo de dólar inválido", store.FxType(market.MEP), store.FxType(market.CCL), store.FxType(market.Oficial)),
		broker:     v.optionalText("broker", in.Broker, 60),
		note:       v.optionalText("note", in.Note, 500),
	}
	return d, v.err()
}

// resolveFx usa el tipo de cambio ingresado o, si no vino, el de esa fecha.
func (a *API) resolveFx(ctx context.Context, t store.FxType, date calendar.Date, given decimal.NullDecimal) (decimal.Decimal, error) {
	if given.Valid {
		return given.Decimal, nil
	}
	fx, err := a.fx.ForDate(ctx, market.FxType(t), date)
	if err != nil {
		return decimal.Zero, err
	}
	if fx == nil {
		return decimal.Zero, httpx.Validation(map[string]string{
			"fxRate": fmt.Sprintf("No encontramos el dólar %s para %s. Ingresalo a mano.", t, date),
		})
	}
	return fx.Rate, nil
}

// assertConsistent recalcula la posición del activo dentro de la transacción: si algún cambio
// dejó una venta mayor a la tenencia de esa fecha, se rechaza y se revierte todo.
func assertConsistent(ctx context.Context, q *store.Queries, assetID uuid.UUID) error {
	ops, err := q.ListAssetOperations(ctx, assetID)
	if err != nil {
		return err
	}
	ratios, err := q.ListAssetRatioChanges(ctx, assetID)
	if err != nil {
		return err
	}
	dops := make([]investments.Operation, len(ops))
	for i, o := range ops {
		dops[i] = toDomainOp(o)
	}
	dratios := make([]investments.RatioChange, len(ratios))
	for i, r := range ratios {
		dratios[i] = toDomainRatio(r)
	}
	_, err = investments.ComputePosition(dops, dratios)
	var oe *investments.OversellError
	if errors.As(err, &oe) {
		return httpx.BadRequest(fmt.Sprintf("No podés vender más de lo que tenés en esa fecha (%s disponibles).", oe.Available.RoundBank(8)))
	}
	return err
}

func brokerID(ctx context.Context, q *store.Queries, name *string) (uuid.NullUUID, error) {
	if name == nil {
		return uuid.NullUUID{}, nil
	}
	id, err := q.UpsertBroker(ctx, *name)
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}

func (a *API) createOperation(w http.ResponseWriter, r *http.Request) error {
	var in operationInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := in.validate()
	if err != nil {
		return err
	}
	fx, err := a.resolveFx(r.Context(), d.fxType, d.date, d.fxRate)
	if err != nil {
		return err
	}

	var id uuid.UUID
	err = a.inTx(r.Context(), func(q *store.Queries) error {
		if _, err := q.GetAsset(r.Context(), d.assetID); err != nil {
			if isNotFound(err) {
				return httpx.NotFound("El activo no existe.")
			}
			return err
		}
		broker, err := brokerID(r.Context(), q, d.broker)
		if err != nil {
			return err
		}
		id, err = q.CreateOperation(r.Context(), store.CreateOperationParams{
			Date: d.date.Time(), AssetID: d.assetID, Side: d.side, Quantity: d.quantity, Price: d.price,
			Currency: d.currency, Commission: d.commission, FxRate: fx, FxType: d.fxType, BrokerID: broker, Note: d.note,
		})
		if err != nil {
			return err
		}
		return assertConsistent(r.Context(), q, d.assetID)
	})
	if err != nil {
		return err
	}
	return created(w, id)
}

func (a *API) updateOperation(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "La operación no existe.")
	if err != nil {
		return err
	}
	var in operationInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d, err := in.validate()
	if err != nil {
		return err
	}
	fx, err := a.resolveFx(r.Context(), d.fxType, d.date, d.fxRate)
	if err != nil {
		return err
	}

	err = a.inTx(r.Context(), func(q *store.Queries) error {
		prev, err := q.GetOperation(r.Context(), id)
		if isNotFound(err) {
			return httpx.NotFound("La operación no existe.")
		}
		if err != nil {
			return err
		}
		broker, err := brokerID(r.Context(), q, d.broker)
		if err != nil {
			return err
		}
		_, err = q.UpdateOperation(r.Context(), store.UpdateOperationParams{
			ID: id, Date: d.date.Time(), AssetID: d.assetID, Side: d.side, Quantity: d.quantity, Price: d.price,
			Currency: d.currency, Commission: d.commission, FxRate: fx, FxType: d.fxType, BrokerID: broker, Note: d.note,
		})
		if pgCode(err) == pgForeignKeyViolation {
			return httpx.NotFound("El activo no existe.")
		}
		if err != nil {
			return err
		}
		// Si la operación cambió de activo, los dos historiales tienen que seguir cerrando.
		if err := assertConsistent(r.Context(), q, d.assetID); err != nil {
			return err
		}
		if prev.AssetID != d.assetID {
			return assertConsistent(r.Context(), q, prev.AssetID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (a *API) deleteOperation(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "La operación ya no existe.")
	if err != nil {
		return err
	}
	err = a.inTx(r.Context(), func(q *store.Queries) error {
		assetID, err := q.DeleteOperation(r.Context(), id)
		if isNotFound(err) {
			return httpx.NotFound("La operación ya no existe.")
		}
		if err != nil {
			return err
		}
		// Borrar una compra puede dejar "huérfana" una venta posterior.
		return assertConsistent(r.Context(), q, assetID)
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (a *API) listBrokers(w http.ResponseWriter, r *http.Request) error {
	names, err := a.q.ListBrokerNames(r.Context())
	if err != nil {
		return err
	}
	if names == nil {
		names = []string{}
	}
	return httpx.JSON(w, http.StatusOK, names)
}

// ───────────────────────── Activos ─────────────────────────

type ratioChangeDTO struct {
	ID            string        `json:"id"`
	EffectiveDate calendar.Date `json:"effectiveDate"`
	OldRatio      string        `json:"oldRatio"`
	NewRatio      string        `json:"newRatio"`
	Note          *string       `json:"note"`
}

// AssetDTO es un activo para el ABM.
type AssetDTO struct {
	ID               string           `json:"id"`
	Symbol           string           `json:"symbol"`
	Name             string           `json:"name"`
	Type             string           `json:"type"`
	Market           string           `json:"market"`
	UnderlyingSymbol *string          `json:"underlyingSymbol"`
	CedearRatio      *string          `json:"cedearRatio"`
	CoingeckoID      *string          `json:"coingeckoId"`
	Color            string           `json:"color"`
	Archived         bool             `json:"archived"`
	TargetPct        string           `json:"targetPct"`
	OperationsCount  int              `json:"operationsCount"`
	RatioChanges     []ratioChangeDTO `json:"ratioChanges"`
}

func (a *API) listAssets(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	assets, err := a.q.ListAssets(ctx)
	if err != nil {
		return err
	}
	counts, err := a.q.CountOperationsByAsset(ctx)
	if err != nil {
		return err
	}
	targets, err := a.q.ListTargets(ctx)
	if err != nil {
		return err
	}
	ratios, err := a.q.ListAllRatioChanges(ctx)
	if err != nil {
		return err
	}

	opCount := map[uuid.UUID]int{}
	for _, c := range counts {
		opCount[c.AssetID] = int(c.Operations)
	}
	targetOf := map[uuid.UUID]decimal.Decimal{}
	for _, t := range targets {
		targetOf[t.AssetID] = t.TargetPct
	}
	ratiosOf := map[uuid.UUID][]ratioChangeDTO{}
	for i := len(ratios) - 1; i >= 0; i-- { // más reciente primero
		rc := ratios[i]
		ratiosOf[rc.AssetID] = append(ratiosOf[rc.AssetID], ratioChangeDTO{
			ID: rc.ID.String(), EffectiveDate: calendar.DateOf(rc.EffectiveDate),
			OldRatio: ser(rc.OldRatio, 8), NewRatio: ser(rc.NewRatio, 8), Note: rc.Note,
		})
	}

	out := make([]AssetDTO, len(assets))
	for i, as := range assets {
		changes := ratiosOf[as.ID]
		if changes == nil {
			changes = []ratioChangeDTO{}
		}
		out[i] = AssetDTO{
			ID: as.ID.String(), Symbol: as.Symbol, Name: as.Name, Type: string(as.Type), Market: string(as.Market),
			UnderlyingSymbol: as.UnderlyingSymbol, CedearRatio: serNull(as.CedearRatio, 8), CoingeckoID: as.CoingeckoID,
			Color: assetColor(as.Color, i), Archived: as.ArchivedAt != nil,
			TargetPct: ser(targetOf[as.ID], 2), OperationsCount: opCount[as.ID], RatioChanges: changes,
		}
	}
	return httpx.JSON(w, http.StatusOK, out)
}

type assetInput struct {
	Symbol           string  `json:"symbol"`
	Name             string  `json:"name"`
	Type             string  `json:"type"`
	Market           string  `json:"market"`
	UnderlyingSymbol *string `json:"underlyingSymbol"`
	CedearRatio      string  `json:"cedearRatio"`
	CoingeckoID      *string `json:"coingeckoId"`
	Color            *string `json:"color"`
}

var symbolRe = regexp.MustCompile(`^[A-Z0-9.\-]{1,15}$`)

// validate normaliza (mayúsculas, minúsculas para CoinGecko), exige lo que cada tipo necesita y
// deriva el mercado: un CEDEAR siempre es BYMA y una cripto, CRYPTO.
func (in assetInput) validate() (store.CreateAssetParams, error) {
	v := newValidator()
	p := store.CreateAssetParams{
		Symbol: strings.ToUpper(strings.TrimSpace(in.Symbol)),
		Name:   v.text("name", in.Name, 80, "Ingresá un nombre"),
		Type: oneOf(v, "type", store.AssetType(in.Type), "Elegí el tipo de activo",
			store.AssetType(investments.Cedear), store.AssetType(investments.Stock), store.AssetType(investments.ETF), store.AssetType(investments.Crypto)),
	}
	v.check(symbolRe.MatchString(p.Symbol), "symbol", "Ticker inválido (letras, números, punto o guion)")

	upper := func(s *string) *string {
		if s == nil || strings.TrimSpace(*s) == "" {
			return nil
		}
		u := strings.ToUpper(strings.TrimSpace(*s))
		return &u
	}
	switch p.Type {
	case store.AssetType(investments.Cedear):
		p.Market = store.Market(market.ExchangeBYMA)
		p.UnderlyingSymbol = upper(in.UnderlyingSymbol)
		v.check(p.UnderlyingSymbol != nil, "underlyingSymbol", "Ingresá el subyacente (ej. SPY)")
		p.CedearRatio = v.optionalDecimal("cedearRatio", in.CedearRatio, num{label: "el ratio", sign: positive, maxDecimals: 8})
		v.check(p.CedearRatio.Valid, "cedearRatio", "Ingresá el ratio de conversión")
	case store.AssetType(investments.Crypto):
		p.Market = store.Market(market.ExchangeCrypto)
		if in.CoingeckoID != nil && strings.TrimSpace(*in.CoingeckoID) != "" {
			id := strings.ToLower(strings.TrimSpace(*in.CoingeckoID))
			p.CoingeckoID = &id
		}
		v.check(p.CoingeckoID != nil, "coingeckoId", "Ingresá el id de CoinGecko (ej. bitcoin)")
	default:
		p.Market = oneOf(v, "market", store.Market(in.Market), "Elegí el mercado", store.Market(market.ExchangeBYMA), store.Market(market.ExchangeUS))
	}
	if in.Color != nil && *in.Color != "" {
		v.check(colorRe.MatchString(*in.Color), "color", "Color inválido")
		p.Color = in.Color
	}
	return p, v.err()
}

func duplicateTicker(err error, symbol string) error {
	if pgCode(err) == pgUniqueViolation {
		return httpx.Conflict(fmt.Sprintf("Ya existe un activo con el ticker %s.", symbol))
	}
	return err
}

func (a *API) createAsset(w http.ResponseWriter, r *http.Request) error {
	var in assetInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	id, err := a.q.CreateAsset(r.Context(), p)
	if err != nil {
		return duplicateTicker(err, p.Symbol)
	}
	return created(w, id)
}

func (a *API) updateAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El activo no existe.")
	if err != nil {
		return err
	}
	var in assetInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	n, err := a.q.UpdateAsset(r.Context(), store.UpdateAssetParams{
		ID: id, Symbol: p.Symbol, Name: p.Name, Type: p.Type, Market: p.Market,
		UnderlyingSymbol: p.UnderlyingSymbol, CedearRatio: p.CedearRatio, CoingeckoID: p.CoingeckoID, Color: p.Color,
	})
	if err != nil {
		return duplicateTicker(err, p.Symbol)
	}
	if n == 0 {
		return httpx.NotFound("El activo no existe.")
	}
	return httpx.NoContent(w)
}

type archiveInput struct {
	Archived bool `json:"archived"`
}

func (a *API) archiveAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El activo no existe.")
	if err != nil {
		return err
	}
	var in archiveInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	err = a.inTx(r.Context(), func(q *store.Queries) error {
		n, err := q.SetAssetArchived(r.Context(), store.SetAssetArchivedParams{ID: id, Archived: in.Archived})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NotFound("El activo no existe.")
		}
		if in.Archived { // un activo archivado deja de contar en la distribución objetivo
			return q.DeleteAssetTarget(r.Context(), id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (a *API) deleteAsset(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El activo no existe.")
	if err != nil {
		return err
	}
	n, err := a.q.DeleteAsset(r.Context(), id)
	// La FK de operation es RESTRICT: la base no deja borrar un activo con operaciones.
	if pgCode(err) == pgForeignKeyViolation {
		return httpx.Conflict("No se puede borrar un activo con operaciones. Archivalo o borrá sus operaciones.")
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("El activo no existe.")
	}
	return httpx.NoContent(w)
}

// ───────────────────────── Cambios de ratio ─────────────────────────

type ratioChangeInput struct {
	EffectiveDate string  `json:"effectiveDate"`
	OldRatio      string  `json:"oldRatio"`
	NewRatio      string  `json:"newRatio"`
	Note          *string `json:"note"`
}

func (a *API) addRatioChange(w http.ResponseWriter, r *http.Request) error {
	assetID, err := pathID(r, "El activo no existe.")
	if err != nil {
		return err
	}
	var in ratioChangeInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	v := newValidator()
	p := store.CreateRatioChangeParams{
		AssetID:       assetID,
		EffectiveDate: v.date("effectiveDate", in.EffectiveDate).Time(),
		OldRatio:      v.decimal("oldRatio", in.OldRatio, num{label: "el ratio anterior", sign: positive, maxDecimals: 8}),
		NewRatio:      v.decimal("newRatio", in.NewRatio, num{label: "el ratio nuevo", sign: positive, maxDecimals: 8}),
		Note:          v.optionalText("note", in.Note, 200),
	}
	if v.ok() {
		v.check(!p.OldRatio.Equal(p.NewRatio), "newRatio", "El ratio nuevo tiene que ser distinto")
	}
	if err := v.err(); err != nil {
		return err
	}

	err = a.inTx(r.Context(), func(q *store.Queries) error {
		err := q.CreateRatioChange(r.Context(), p)
		switch pgCode(err) {
		case pgUniqueViolation:
			return httpx.Conflict("Ya hay un cambio de ratio en esa fecha.")
		case pgForeignKeyViolation:
			return httpx.NotFound("El activo no existe.")
		}
		if err != nil {
			return err
		}
		// El ratio vigente del activo es el del cambio más reciente.
		latest, err := q.LatestRatioChange(r.Context(), assetID)
		if err != nil {
			return err
		}
		if err := q.SetAssetCedearRatio(r.Context(), store.SetAssetCedearRatioParams{ID: assetID, CedearRatio: decimal.NewNullDecimal(latest.NewRatio)}); err != nil {
			return err
		}
		return assertConsistent(r.Context(), q, assetID)
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (a *API) deleteRatioChange(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "El cambio de ratio no existe.")
	if err != nil {
		return err
	}
	err = a.inTx(r.Context(), func(q *store.Queries) error {
		assetID, err := q.DeleteRatioChange(r.Context(), id)
		if isNotFound(err) {
			return httpx.NotFound("El cambio de ratio no existe.")
		}
		if err != nil {
			return err
		}
		return assertConsistent(r.Context(), q, assetID)
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// ───────────────────────── Distribución objetivo ─────────────────────────

type targetInput struct {
	AssetID   string `json:"assetId"`
	TargetPct string `json:"targetPct"`
}

// targetTolerance absorbe redondeos al tipear porcentajes (33,33 + 33,33 + 33,34).
var targetTolerance = decimal.RequireFromString("0.01")

func validateTargets(rows []targetInput) ([]store.InsertTargetParams, error) {
	v := newValidator()
	out := make([]store.InsertTargetParams, 0, len(rows))
	total := decimal.Zero
	seen := map[uuid.UUID]bool{}
	for i, row := range rows {
		field := fmt.Sprintf("targets.%d", i)
		id := v.id(field+".assetId", row.AssetID, "Activo inválido")
		pct := v.decimal(field+".targetPct", row.TargetPct, num{label: "el objetivo", sign: nonNegative, maxDecimals: 2})
		v.check(pct.LessThanOrEqual(money.Hundred), field+".targetPct", "Ningún objetivo puede superar 100%")
		v.check(!seen[id], field+".assetId", "Hay un activo repetido")
		seen[id] = true
		total = total.Add(pct)
		if pct.IsPositive() {
			out = append(out, store.InsertTargetParams{AssetID: id, TargetPct: pct})
		}
	}
	if v.ok() && total.IsPositive() && total.Sub(money.Hundred).Abs().GreaterThan(targetTolerance) {
		v.fail("targets", fmt.Sprintf("Los objetivos tienen que sumar 100%% (hoy suman %s%%)", total.StringFixed(2)))
	}
	return out, v.err()
}

func (a *API) saveTargets(w http.ResponseWriter, r *http.Request) error {
	var rows []targetInput
	if err := httpx.Decode(w, r, &rows); err != nil {
		return err
	}
	targets, err := validateTargets(rows)
	if err != nil {
		return err
	}
	// Se reemplaza la distribución completa, de forma atómica.
	err = a.inTx(r.Context(), func(q *store.Queries) error {
		if err := q.DeleteAllTargets(r.Context()); err != nil {
			return err
		}
		for _, t := range targets {
			err := q.InsertTarget(r.Context(), t)
			if pgCode(err) == pgForeignKeyViolation {
				return httpx.BadRequest("Uno de los activos no existe.")
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}
