package domain

import "regexp"

// patronIDConductor acepta identificadores que no necesitan codificación en una ruta HTTP:
// letras, números, guion y guion bajo, de 1 a 128 caracteres. Es deliberadamente estricto: el
// contrato de perfiles usa identificadores opacos como "usr-12".
var patronIDConductor = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// IDConductorValido indica si el identificador se puede insertar sin escapar en la ruta de
// reputación. Es la única definición: la capa HTTP y el cliente de reputación la comparten.
func IDConductorValido(id string) bool {
	return patronIDConductor.MatchString(id)
}
