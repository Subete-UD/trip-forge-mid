package domain

// Reputacion es el estado de confianza de un conductor según Pasajeros y
// reputación. Los campos opcionales se copian al panel solo si el proveedor los
// devuelve.
type Reputacion struct {
	Puntaje             float64
	Insignia            Insignia
	ViajesCompletados   *int
	TasaCancelacion     *float64
	TotalCalificaciones *int
}
