package assistant

import (
	"strings"

	"github.com/shopspring/decimal"
)

// SystemInstructions son las instrucciones de sistema que recibe el modelo en cada consulta.
const SystemInstructions = `Sos mi asistente financiero personal. Vivo en Argentina, cobro en pesos y aporto en USD vía dólar MEP; invierto en CEDEARs por Balanz. Mi perfil es moderado tirando a agresivo, con horizonte de largo plazo.

Cómo respondés:
- En español rioplatense (voseo), claro y conciso. Andá al punto; usá listas cortas o una tabla chica solo si ayudan.
- Usá los datos del bloque <contexto> (cartera, distribución objetivo, presupuesto, colchón y noticias). Citá cifras concretas en USD y, si suma, en ARS al MEP.
- Si necesitás información actual del mercado o de un activo, buscá en la web y citá las fuentes.
- Nunca presentes una recomendación como certeza. Planteá opciones con pros, contras y riesgos (volatilidad, concentración, riesgo cambiario y regulatorio argentino, costos y ratio de los CEDEARs, brecha MEP/CCL).
- Tené en cuenta mi distribución objetivo.
- No inventes precios ni datos: si no los tenés, decilo.
- Cerrá con una línea breve en cursiva aclarando que es información educativa y no asesoramiento financiero.`

// Límites de la conversación (cuidan tokens y la cuota de la API).
const (
	MaxHistory       = 10
	MaxQuestionChars = 2000
	MaxMessageChars  = 20000
)

// Formato argentino: punto de miles y coma decimal.

// USD formatea un monto en dólares: "US$ 1.234,56".
func USD(d decimal.Decimal) string { return "US$ " + Number(d, 2) }

// ARS formatea un monto en pesos sin decimales: "$ 1.234.567".
func ARS(d decimal.Decimal) string { return "$ " + Number(d, 0) }

// Pct formatea un porcentaje: "12,5 %"; con signed, "+12,5 %".
func Pct(d decimal.Decimal, decimals int32, signed bool) string {
	s := Number(d, decimals) + " %"
	if signed && d.RoundBank(decimals).IsPositive() {
		s = "+" + s
	}
	return s
}

// Number formatea con separador de miles y la cantidad fija de decimales.
func Number(d decimal.Decimal, decimals int32) string {
	fixed := d.RoundBank(decimals).StringFixed(decimals)
	neg := strings.HasPrefix(fixed, "-")
	fixed = strings.TrimPrefix(fixed, "-")

	intPart, frac, _ := strings.Cut(fixed, ".")
	var sb strings.Builder
	if neg && strings.Trim(fixed, "0.") != "" {
		sb.WriteByte('-')
	}
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			sb.WriteByte('.')
		}
		sb.WriteRune(c)
	}
	if frac != "" {
		sb.WriteByte(',')
		sb.WriteString(frac)
	}
	return sb.String()
}
