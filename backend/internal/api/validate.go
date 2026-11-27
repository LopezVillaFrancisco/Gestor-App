package api

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/calendar"
	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
)

// validator acumula errores por campo para devolverlos todos juntos (el formulario marca cada
// input). Cada método devuelve el valor ya normalizado; si es inválido, registra el error y
// devuelve el valor cero.
type validator struct {
	fields map[string]string
}

func newValidator() *validator { return &validator{fields: map[string]string{}} }

func (v *validator) fail(field, msg string) {
	if _, exists := v.fields[field]; !exists { // el primer error de cada campo es el más útil
		v.fields[field] = msg
	}
}

func (v *validator) ok() bool { return len(v.fields) == 0 }

// err devuelve un 400 con el detalle por campo, o nil si todo es válido.
func (v *validator) err() error {
	if v.ok() {
		return nil
	}
	return httpx.Validation(v.fields)
}

func (v *validator) check(cond bool, field, msg string) {
	if !cond {
		v.fail(field, msg)
	}
}

// sign es la restricción de signo de un número.
type sign int

const (
	anySign sign = iota
	positive
	nonNegative
)

// num describe cómo validar un número que llega como texto.
type num struct {
	label       string // "el monto", "la cantidad"...
	sign        sign
	maxDecimals int
}

// decimal valida un número escrito por el usuario: acepta coma o punto decimal y espacios, pero
// no separadores de miles (¿"1.500" es mil quinientos o uno con cinco?).
func (v *validator) decimal(field, raw string, n num) decimal.Decimal {
	s := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	s = strings.Replace(s, ",", ".", 1)
	if s == "" {
		v.fail(field, "Ingresá "+n.label)
		return decimal.Zero
	}
	maxDec := n.maxDecimals
	if maxDec == 0 {
		maxDec = 10
	}
	if !decimalRe(maxDec).MatchString(s) {
		v.fail(field, capitalize(n.label)+" no es un número válido")
		return decimal.Zero
	}
	d := decimal.RequireFromString(s)
	switch {
	case n.sign == positive && !d.IsPositive():
		v.fail(field, capitalize(n.label)+" tiene que ser mayor a 0")
	case n.sign == nonNegative && d.IsNegative():
		v.fail(field, capitalize(n.label)+" no puede ser negativo")
	}
	return d
}

// optionalDecimal es como decimal, pero vacío es válido (Valid = false).
func (v *validator) optionalDecimal(field, raw string, n num) decimal.NullDecimal {
	if strings.TrimSpace(raw) == "" {
		return decimal.NullDecimal{}
	}
	return decimal.NewNullDecimal(v.decimal(field, raw, n))
}

// decimalRes tiene precompiladas las precisiones que se usan. Se arma una sola vez al iniciar y
// después solo se lee, así es seguro entre goroutines.
var decimalRes = func() map[int]*regexp.Regexp {
	m := map[int]*regexp.Regexp{}
	for _, n := range []int{2, 4, 6, 8, 10} {
		m[n] = compileDecimalRe(n)
	}
	return m
}()

func compileDecimalRe(maxDec int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`^-?\d+(\.\d{1,%d})?$`, maxDec))
}

func decimalRe(maxDec int) *regexp.Regexp {
	if re, ok := decimalRes[maxDec]; ok {
		return re
	}
	return compileDecimalRe(maxDec)
}

func (v *validator) date(field, raw string) calendar.Date {
	d, err := calendar.ParseDate(strings.TrimSpace(raw))
	if err != nil {
		v.fail(field, "Ingresá la fecha (AAAA-MM-DD)")
	}
	return d
}

// text valida un texto obligatorio.
func (v *validator) text(field, raw string, max int, emptyMsg string) string {
	s := strings.TrimSpace(raw)
	switch {
	case s == "":
		v.fail(field, emptyMsg)
	case utf8.RuneCountInString(s) > max:
		v.fail(field, fmt.Sprintf("Máximo %d caracteres", max))
	}
	return s
}

// optionalText devuelve nil si viene vacío.
func (v *validator) optionalText(field string, raw *string, max int) *string {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil
	}
	if utf8.RuneCountInString(s) > max {
		v.fail(field, fmt.Sprintf("Máximo %d caracteres", max))
	}
	return &s
}

func (v *validator) id(field, raw, msg string) uuid.UUID {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		v.fail(field, msg)
	}
	return id
}

// oneOf valida que el valor esté entre los permitidos.
func oneOf[T ~string](v *validator, field string, val T, msg string, allowed ...T) T {
	if !slices.Contains(allowed, val) {
		v.fail(field, msg)
	}
	return val
}

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// capitalize saca el artículo y pone mayúscula: "el monto" → "Monto".
func capitalize(label string) string {
	for _, art := range []string{"el ", "la ", "los ", "las "} {
		label = strings.TrimPrefix(label, art)
	}
	if label == "" {
		return label
	}
	r, size := utf8.DecodeRuneInString(label)
	return strings.ToUpper(string(r)) + label[size:]
}
