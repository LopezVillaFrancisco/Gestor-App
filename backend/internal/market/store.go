package market

import (
	"context"
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
)

// Lo que el paquete necesita de la base, separado por responsabilidad. PostgresStore implementa
// todo; en los tests se usa una implementación en memoria.

// StateStore guarda la frescura de cada proveedor y el lease de refresco.
type StateStore interface {
	// LastSuccess es el último refresco exitoso (nil si nunca hubo).
	LastSuccess(ctx context.Context, provider string) (*time.Time, error)
	// AcquireLease toma el lease por d si está libre. Es atómico: entre requests concurrentes,
	// solo una lo consigue.
	AcquireLease(ctx context.Context, provider string, d time.Duration) (bool, error)
	MarkSuccess(ctx context.Context, provider string) error
	MarkFailure(ctx context.Context, provider, msg string) error
}

// StoredQuote es la última cotización conocida de un símbolo en una fuente.
type StoredQuote struct {
	Symbol    string
	Source    string
	PriceARS  decimal.NullDecimal
	PriceUSD  decimal.NullDecimal
	ChangePct decimal.NullDecimal
	AsOf      time.Time
	FetchedAt time.Time
}

// QuoteStore guarda cotizaciones.
type QuoteStore interface {
	UpsertQuotes(ctx context.Context, quotes []StoredQuote) error
	ListQuotes(ctx context.Context, symbols []string) ([]StoredQuote, error)
}

// FxType es el tipo de dólar.
type FxType string

const (
	MEP     FxType = "MEP"
	CCL     FxType = "CCL"
	Oficial FxType = "OFICIAL"
)

// FxTypes son todos los tipos, en el orden en que se muestran.
var FxTypes = []FxType{MEP, CCL, Oficial}

// FxRate es la cotización de un tipo de dólar en un día.
type FxRate struct {
	Type      FxType
	Date      calendar.Date
	Buy       decimal.Decimal
	Sell      decimal.Decimal
	Source    string
	FetchedAt time.Time
}

// FxStore guarda cotizaciones del dólar.
type FxStore interface {
	// UpsertFxRate guarda la cotización, pisando la del mismo tipo y día.
	UpsertFxRate(ctx context.Context, r FxRate) error
	// InsertFxRateIfMissing la guarda solo si no hay una para ese tipo y día.
	InsertFxRateIfMissing(ctx context.Context, r FxRate) error
	GetFxRate(ctx context.Context, t FxType, date calendar.Date) (*FxRate, error)
	// LatestFxRates es la cotización más reciente de cada tipo.
	LatestFxRates(ctx context.Context) ([]FxRate, error)
}

// Doc es un documento externo cacheado.
type Doc struct {
	Payload   json.RawMessage
	FetchedAt time.Time
}

// DocStore guarda documentos (perfil y noticias).
type DocStore interface {
	GetDoc(ctx context.Context, key string) (*Doc, error)
	UpsertDoc(ctx context.Context, key string, payload json.RawMessage) error
}
