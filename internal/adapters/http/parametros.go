package httpapi

import "github.com/Subete-UD/trip-forge-mid/internal/domain"

// IDConductorValido indica si el identificador se puede insertar sin escapar en la ruta de
// reputación. Evita la doble codificación de la URL y los segmentos inesperados. La definición
// vive en domain para que el cliente de reputación use exactamente la misma.
func IDConductorValido(id string) bool {
	return domain.IDConductorValido(id)
}
