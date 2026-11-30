package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const maxCuerpo = 1 << 20

func decodificar(w http.ResponseWriter, r *http.Request, destino any) error {
	tipo, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || tipo != "application/json" {
		return &ErrorValidacion{Campo: "Content-Type", Motivo: "debe ser application/json"}
	}

	decodificador := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCuerpo))
	decodificador.DisallowUnknownFields()
	if err := decodificador.Decode(destino); err != nil {
		return errorDeDecodificacion(err)
	}
	if err := decodificador.Decode(new(struct{})); !errors.Is(err, io.EOF) {
		if err == nil {
			// Un segundo valor JSON válido (por ejemplo `{...}{}` o
			// `{...} null`) decodifica sin error: el cuerpo debe contener un
			// único objeto.
			return &ErrorValidacion{Campo: "cuerpo", Motivo: "contiene datos después del objeto"}
		}
		return errorDeDecodificacion(err)
	}
	return nil
}

func errorDeDecodificacion(err error) error {
	if err == nil {
		// Defensa: un fallo sin detalle no debe convertirse en pánico.
		return &ErrorValidacion{Campo: "cuerpo", Motivo: "no es un JSON válido"}
	}
	var excedido *http.MaxBytesError
	if errors.As(err, &excedido) {
		return &ErrorValidacion{Campo: "cuerpo", Motivo: "supera el límite de 1 MB"}
	}
	if errors.Is(err, io.EOF) {
		return &ErrorValidacion{Campo: "cuerpo", Motivo: "es obligatorio"}
	}
	var tipo *json.UnmarshalTypeError
	if errors.As(err, &tipo) && tipo.Field != "" {
		return &ErrorValidacion{Campo: tipo.Field, Motivo: "tiene un tipo de dato inválido"}
	}
	if strings.Contains(err.Error(), "unknown field") {
		return &ErrorValidacion{Campo: "cuerpo", Motivo: "contiene campos desconocidos"}
	}
	return &ErrorValidacion{Campo: "cuerpo", Motivo: "no es un JSON válido"}
}
