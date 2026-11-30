package arquitectura

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDependenciasHexagonales defiende la regla de capas del MID:
//
//	domain  → solo stdlib (nada de adapters, net/http ni chi)
//	app     → domain + stdlib (nada de adapters)
//	adapters → app + domain + stdlib
//
// El test recorre los fuentes y falla si aparece una dependencia prohibida,
// así un PR no puede colar una importación que rompa la arquitectura.
func TestDependenciasHexagonales(t *testing.T) {
	// El test corre con el directorio internal/ como raíz de trabajo.
	dominio := filepath.Join(".", "domain")
	for _, fichero := range ficherosGo(t, dominio) {
		for _, imp := range importsDe(t, fichero) {
			if strings.Contains(imp, "/internal/adapters") ||
				imp == "net/http" || strings.HasPrefix(imp, "github.com/go-chi/") {
				t.Errorf("%s importa %q: domain no puede depender de adapters ni de HTTP", fichero, imp)
			}
		}
	}

	aplicacion := filepath.Join(".", "app")
	for _, fichero := range ficherosGo(t, aplicacion) {
		for _, imp := range importsDe(t, fichero) {
			if strings.Contains(imp, "/internal/adapters") {
				t.Errorf("%s importa %q: app no puede depender de adapters", fichero, imp)
			}
		}
	}
}

func ficherosGo(t *testing.T, dir string) []string {
	t.Helper()
	var ficheros []string
	err := filepath.Walk(dir, func(ruta string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(ruta, ".go") {
			ficheros = append(ficheros, ruta)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("recorrer %s: %v", dir, err)
	}
	return ficheros
}

func importsDe(t *testing.T, fichero string) []string {
	t.Helper()
	fset := token.NewFileSet()
	parseado, err := parser.ParseFile(fset, fichero, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parsear %s: %v", fichero, err)
	}
	var imports []string
	for _, espec := range parseado.Imports {
		imports = append(imports, strings.Trim(espec.Path.Value, `"`))
	}
	return imports
}
