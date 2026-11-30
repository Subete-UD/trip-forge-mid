package domain

import "testing"

func TestNuevoTrazadoValidoCopiaLosPuntos(t *testing.T) {
	puntos := []Punto{
		{Latitud: 4.6486, Longitud: -74.0645},
		{Latitud: 4.7012, Longitud: -74.0415},
	}
	trazado, err := NuevoTrazado(puntos)
	if err != nil {
		t.Fatalf("NuevoTrazado: %v", err)
	}
	if len(trazado) != 2 {
		t.Fatalf("puntos=%d", len(trazado))
	}
	puntos[0] = Punto{Latitud: 0, Longitud: 0}
	if trazado[0].Latitud != 4.6486 || trazado[0].Longitud != -74.0645 {
		t.Fatal("NuevoTrazado debe copiar los puntos")
	}
}

func TestNuevoTrazadoRechazaMenosDeDosPuntos(t *testing.T) {
	if _, err := NuevoTrazado(nil); err != ErrTrazadoInvalido {
		t.Fatalf("err=%v", err)
	}
	if _, err := NuevoTrazado([]Punto{{Latitud: 4.6, Longitud: -74}}); err != ErrTrazadoInvalido {
		t.Fatalf("err=%v", err)
	}
}

func TestNuevoTrazadoRechazaCoordenadaFueraDeRango(t *testing.T) {
	_, err := NuevoTrazado([]Punto{
		{Latitud: 4.6, Longitud: -74},
		{Latitud: 91, Longitud: -74},
	})
	if err != ErrTrazadoInvalido {
		t.Fatalf("err=%v", err)
	}
}
