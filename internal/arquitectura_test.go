package arquitectura

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulo = "github.com/Subete-UD/trip-forge-mid"

// Las dependencias apuntan hacia adentro: adapters usa app y app usa domain.
//
//   - domain solo conoce la biblioteca estándar, sin os ni net/http: no lee el entorno ni habla HTTP.
//   - app conoce a domain y la biblioteca estándar, sin os ni net/http, y nunca a los adaptadores,
//     a internal/config ni a paquetes de terceros: los puertos los declara app y los implementan
//     los adaptadores.
//   - un adaptador no importa a otro adaptador, salvo la base HTTP compartida (gateway): se hablan a
//     través de app.
type regla struct {
	paquete   string
	permitido func(importado string) bool
	porque    string
}

func reglas() []regla {
	return []regla{
		{"domain", func(i string) bool { return esEstandar(i) && !prohibidoEnElNucleo(i) },
			"domain solo puede importar la biblioteca estándar, sin os ni net/http"},
		{"app", func(i string) bool {
			return (esEstandar(i) && !prohibidoEnElNucleo(i)) || i == modulo+"/internal/domain"
		}, "app solo puede importar domain y la biblioteca estándar, sin os ni net/http"},
	}
}

func esEstandar(importado string) bool {
	primero, _, _ := strings.Cut(importado, "/")
	return !strings.Contains(primero, ".")
}

func prohibidoEnElNucleo(importado string) bool {
	return importado == "os" || importado == "net/http" || strings.HasPrefix(importado, "net/http/")
}

func TestElNucleoSoloDependeHaciaAdentro(t *testing.T) {
	for _, r := range reglas() {
		t.Run(r.paquete, func(t *testing.T) {
			for _, archivo := range archivosDe(t, r.paquete) {
				for _, importado := range importsDe(t, archivo) {
					if !r.permitido(importado) {
						t.Errorf("%s importa %q: %s", archivo, importado, r.porque)
					}
				}
			}
		})
	}
}

func TestUnAdaptadorNoImportaAOtroAdaptador(t *testing.T) {
	adaptadores, err := filepath.Glob(filepath.Join("adapters", "*"))
	if err != nil || len(adaptadores) == 0 {
		t.Fatalf("no se encontraron adaptadores: %v", err)
	}
	for _, dir := range adaptadores {
		propio := filepath.Base(dir)
		t.Run(propio, func(t *testing.T) {
			for _, archivo := range archivosDe(t, dir) {
				for _, importado := range importsDe(t, archivo) {
					if violaAislamiento(importado, propio) {
						t.Errorf("%s importa %q: un adaptador no puede depender de otro", archivo, importado)
					}
				}
			}
		})
	}
}

// baseCompartida es el cliente HTTP base que usan ors, reputacion y rutascrud: importarlo es la
// forma prevista de reutilizarlo. Cualquier otro vínculo entre adaptadores pasa por app.
const baseCompartida = modulo + "/internal/adapters/gateway"

func violaAislamiento(importado, propio string) bool {
	prefijo := modulo + "/internal/adapters/"
	if importado == baseCompartida || strings.HasPrefix(importado, baseCompartida+"/") {
		return false
	}
	return strings.HasPrefix(importado, prefijo) && !strings.HasPrefix(importado, prefijo+propio)
}

// Estas pruebas comprueban el comprobador: cada violación escrita a propósito debe detectarse.
// Sin ellas un test de arquitectura que nunca falla pasaría por bueno.
func TestLasReglasDetectanCadaViolacion(t *testing.T) {
	casos := []struct {
		nombre    string
		paquete   string
		importa   string
		detecta   bool
		adaptador string
	}{
		{"domain lee el entorno", "domain", "os", true, ""},
		{"domain habla HTTP", "domain", "net/http", true, ""},
		{"domain usa un tercero", "domain", "github.com/go-chi/chi/v5", true, ""},
		{"domain importa app", "domain", modulo + "/internal/app", true, ""},
		{"domain importa config", "domain", modulo + "/internal/config", true, ""},
		{"domain usa fmt", "domain", "fmt", false, ""},
		{"app lee el entorno", "app", "os", true, ""},
		{"app habla HTTP", "app", "net/http/httptest", true, ""},
		{"app importa un adaptador", "app", modulo + "/internal/adapters/ors", true, ""},
		{"app importa config", "app", modulo + "/internal/config", true, ""},
		{"app usa un tercero", "app", "github.com/go-chi/chi/v5", true, ""},
		{"app importa domain", "app", modulo + "/internal/domain", false, ""},
		{"app usa context", "app", "context", false, ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			violacion := false
			for _, r := range reglas() {
				if r.paquete == c.paquete && !r.permitido(c.importa) {
					violacion = true
				}
			}
			if violacion != c.detecta {
				t.Fatalf("importar %q desde %s: violación detectada = %v, se esperaba %v", c.importa, c.paquete, violacion, c.detecta)
			}
		})
	}
	if !violaAislamiento(modulo+"/internal/adapters/ors", "reputacion") {
		t.Error("el adaptador reputacion importando al de ors debía detectarse")
	}
	if violaAislamiento(baseCompartida, "ors") {
		t.Error("importar la base compartida gateway está permitido")
	}
	if violaAislamiento(modulo+"/internal/adapters/http", "http") || violaAislamiento("github.com/go-chi/chi/v5", "http") {
		t.Error("un adaptador puede importarse a sí mismo y usar terceros")
	}
}

// archivosDe lista los .go de un directorio de internal, sin las pruebas.
func archivosDe(t *testing.T, dir string) []string {
	t.Helper()
	archivos, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("buscar archivos de %s: %v", dir, err)
	}
	var fuentes []string
	for _, archivo := range archivos {
		if !strings.HasSuffix(archivo, "_test.go") {
			fuentes = append(fuentes, archivo)
		}
	}
	if len(fuentes) == 0 {
		t.Fatalf("no se encontraron archivos en %s", dir)
	}
	return fuentes
}

func importsDe(t *testing.T, archivo string) []string {
	t.Helper()
	if _, err := os.Stat(archivo); err != nil {
		t.Fatalf("leer %s: %v", archivo, err)
	}
	fuente, err := parser.ParseFile(token.NewFileSet(), archivo, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsear %s: %v", archivo, err)
	}
	var rutas []string
	for _, importado := range fuente.Imports {
		rutas = append(rutas, strings.Trim(importado.Path.Value, `"`))
	}
	return rutas
}
