package httpapi

import "regexp"

// patronIDConductor acepta identificadores que no necesitan codificación en
// una ruta HTTP. Es deliberadamente estricto: el contrato de perfiles usa
// identificadores opacos como "usr-12".
var patronIDConductor = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// IDConductorValido indica si el identificador se puede insertar sin escapar
// en la ruta de reputación. Evita la doble codificación de la URL y los
// segmentos inesperados.
func IDConductorValido(id string) bool {
	return patronIDConductor.MatchString(id)
}
