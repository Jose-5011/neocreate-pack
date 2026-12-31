package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// Ninguna prueba debe ver los launchers reales. En Windows las rutas salen de APPDATA y USERPROFILE, no de HOME.
func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "neocreate-pruebas")
	if err != nil {
		panic(err)
	}
	for k, v := range varsCasa(d) {
		os.Setenv(k, v)
	}
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

func varsCasa(h string) map[string]string {
	return map[string]string{
		"HOME": h, "USERPROFILE": h, "XDG_DATA_HOME": "",
		"APPDATA": filepath.Join(h, "AppData", "Roaming"), "LOCALAPPDATA": filepath.Join(h, "AppData", "Local"),
		"ProgramData": filepath.Join(h, "ProgramData"),
	}
}

// Carpeta personal temporal propia de una prueba.
func casaTemporal(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	for k, v := range varsCasa(h) {
		t.Setenv(k, v)
	}
	return h
}

func escribir(t *testing.T, f, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

const nfPrueba = "21.1.269"

// Deja NeoForge "instalado" en el .minecraft temporal y una lanzadera local, para correr los flujos completos sin red.
func prepararFlujo(t *testing.T, h string) *cliente {
	t.Helper()
	mc := carpetaOficial()
	escribir(t, filepath.Join(mc, "versions", "neoforge-"+nfPrueba, "neoforge-"+nfPrueba+".json"), `{"arguments":{"game":["--fml.mcVersion","1.21.1","--fml.neoFormVersion","20240808.144430"]}}`)
	cl := filepath.Join(mc, "libraries", "net", "minecraft", "client", "1.21.1-20240808.144430")
	escribir(t, filepath.Join(mc, "libraries", "net", "neoforged", "neoforge", nfPrueba, "neoforge-"+nfPrueba+"-client.jar"), "x")
	escribir(t, filepath.Join(cl, "client-1.21.1-20240808.144430-srg.jar"), "x")
	escribir(t, filepath.Join(cl, "client-1.21.1-20240808.144430-extra.jar"), "x")
	jar := filepath.Join(h, "lanzadera.jar")
	escribir(t, jar, "JAR")
	*fLanzadera, *fRAM, *fSi = jar, 5, true
	rep = silencio{}
	t.Cleanup(func() { *fLanzadera, *fRAM, *fSi, rep = "", 0, false, consola{} })
	return &cliente{Version: "1.0.0", Minecraft: "1.21.1", Neoforge: nfPrueba}
}

func TestMemoria(t *testing.T) {
	for ram, want := range map[int]int{32: 8, 16: 8, 15: 8, 14: 6, 12: 6, 11: 4, 8: 4, 7: 4, 4: 4, 0: 4} {
		if got := memoriaGB(ram); got != want {
			t.Errorf("ram %d: %d, quería %d", ram, got, want)
		}
	}
}

func TestRutasRedirigidas(t *testing.T) {
	h := casaTemporal(t)
	mc, gd := filepath.Join(h, ".minecraft"), filepath.Join(h, ".neocreate")
	switch runtime.GOOS {
	case "windows":
		mc, gd = filepath.Join(h, "AppData", "Roaming", ".minecraft"), filepath.Join(h, "AppData", "Roaming", ".neocreate")
	case "darwin":
		mc, gd = filepath.Join(datosApp(), "minecraft"), filepath.Join(datosApp(), "neocreate")
	}
	if got := carpetaOficial(); got != mc {
		t.Error(got)
	}
	if got := gameDirPropio(); got != gd {
		t.Error(got)
	}
	// InstanceDir de prismlauncher.cfg
	os.MkdirAll(dirPrism(), 0o755)
	os.WriteFile(filepath.Join(dirPrism(), "prismlauncher.cfg"), []byte("[General]\nInstanceDir="+filepath.Join(h, "inst")+"\n"), 0o644)
	if got := dirInstanciasPrism(); got != filepath.Join(h, "inst") {
		t.Error(got)
	}
}

func TestPerfilConservaYEsIdempotente(t *testing.T) {
	d := t.TempDir()
	ruta := filepath.Join(d, "launcher_profiles.json")
	os.WriteFile(ruta, []byte(`{"profiles":{"otro":{"name":"x","extra":[1,2]}},"settings":{"crashAssistance":true,"big":1000000},"version":3,"raro":{"a":null}}`), 0o644)
	aplicar := func() string {
		m, err := leerJSON(ruta)
		if err != nil {
			t.Fatal(err)
		}
		aplicarPerfil(m, "/gd", "21.1.269", "-Xmx4G -javaagent:/j.jar", t0)
		if err := guardarJSON(ruta, m); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(ruta)
		return string(b)
	}
	a, b := aplicar(), aplicar()
	if a != b {
		t.Error("no es idempotente")
	}
	var m map[string]any
	json.Unmarshal([]byte(a), &m)
	p := m["profiles"].(map[string]any)
	if !reflect.DeepEqual(p["otro"], map[string]any{"name": "x", "extra": []any{1.0, 2.0}}) {
		t.Error("perdió el perfil ajeno")
	}
	if m["raro"] == nil || m["version"] != 3.0 || !strings.Contains(a, "1000000") {
		t.Error("perdió claves ajenas o cambió números")
	}
	sc := p["neocreate"].(map[string]any)
	if sc["lastVersionId"] != "neoforge-21.1.269" || sc["gameDir"] != "/gd" || sc["type"] != "custom" || sc["javaArgs"] != "-Xmx4G -javaagent:/j.jar" {
		t.Errorf("perfil mal: %v", sc)
	}
	if bak, err := respaldar(ruta, t0); err != nil || !strings.Contains(bak, ".bak-neocreate-20260102-030405") {
		t.Error("respaldo", bak, err)
	}
}

func TestPrism(t *testing.T) {
	inst := filepath.Join(t.TempDir(), "instances", "NeoCreate")
	for i := 0; i < 2; i++ {
		if err := instanciaPrism(inst, 4, "-javaagent:/j.jar", "1.21.1", "21.1.269"); err != nil {
			t.Fatal(err)
		}
	}
	cfg, _ := os.ReadFile(filepath.Join(inst, "instance.cfg"))
	for _, k := range []string{"[General]", "InstanceType=OneSix", "name=NeoCreate", "OverrideJavaArgs=true", "JvmArgs=-javaagent:/j.jar", "OverrideMemory=true", "MaxMemAlloc=4096", "MinMemAlloc=1024"} {
		if strings.Count(string(cfg), k) != 1 {
			t.Errorf("falta o repetido %q en:\n%s", k, cfg)
		}
	}
	var pk struct {
		Components []map[string]any
		FormatVer  int `json:"formatVersion"`
	}
	b, _ := os.ReadFile(filepath.Join(inst, "mmc-pack.json"))
	if err := json.Unmarshal(b, &pk); err != nil || len(pk.Components) != 2 || pk.Components[1]["version"] != "21.1.269" || pk.FormatVer != 1 {
		t.Errorf("mmc-pack mal: %s %v", b, err)
	}
	// Una instancia previa conserva sus otras claves.
	os.WriteFile(filepath.Join(inst, "instance.cfg"), []byte("[General]\nJvmArgs=viejo\nlastLaunchTime=5\n"), 0o644)
	instanciaPrism(inst, 3, "-javaagent:/n.jar", "1.21.1", "21.1.269")
	cfg, _ = os.ReadFile(filepath.Join(inst, "instance.cfg"))
	if !strings.Contains(string(cfg), "lastLaunchTime=5") || !strings.Contains(string(cfg), "JvmArgs=-javaagent:/n.jar") || strings.Contains(string(cfg), "viejo") {
		t.Errorf("actualización mal:\n%s", cfg)
	}
}

func TestParcheCurseForge(t *testing.T) {
	f := filepath.Join(t.TempDir(), "minecraftinstance.json")
	os.WriteFile(f, []byte(`{"name":"NeoCreate","javaArgsOverride":null,"otro":{"x":1}}`), 0o644)
	for i := 0; i < 2; i++ {
		pres, err := parcharCF(f, "-javaagent:/j.jar", 8, t0)
		if err != nil || !pres {
			t.Fatal(pres, err)
		}
	}
	m, _ := leerJSON(f)
	if m["isMemoryOverride"] != true || fmt.Sprint(m["allocatedMemory"]) != "8192" {
		t.Error("no subió la memoria", m)
	}
	os.WriteFile(f, []byte(`{"javaArgsOverride":null,"isMemoryOverride":true,"allocatedMemory":6000}`), 0o644)
	parcharCF(f, "-javaagent:/j.jar", 8, t0)
	if p, _ := leerJSON(f); fmt.Sprint(p["allocatedMemory"]) != "6000" {
		t.Error("pisó la memoria elegida por el jugador", p)
	}
	if m["javaArgsOverride"] != "-javaagent:/j.jar" || m["name"] != "NeoCreate" || m["otro"] == nil {
		t.Errorf("%v", m)
	}
	if mm, _ := filepath.Glob(f + ".bak-neocreate-*"); len(mm) != 1 {
		t.Error("respaldo", mm)
	}
}

func TestZipCurseForge(t *testing.T) {
	d := t.TempDir()
	jar := filepath.Join(d, "a.jar")
	os.WriteFile(jar, []byte("JAR"), 0o644)
	z := filepath.Join(d, "x.zip")
	if err := zipCurseForge(z, jar, "1.21.1", "21.1.269", "1.5.1"); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(z)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	nombres := map[string]bool{}
	for _, f := range r.File {
		nombres[f.Name] = true
		if f.Name == "manifest.json" {
			rc, _ := f.Open()
			var m map[string]any
			json.NewDecoder(rc).Decode(&m)
			ml := m["minecraft"].(map[string]any)["modLoaders"].([]any)[0].(map[string]any)
			if ml["id"] != "neoforge-21.1.269" || ml["primary"] != true || m["overrides"] != "overrides" {
				t.Errorf("manifest mal: %v", m)
			}
		}
	}
	if !nombres["manifest.json"] || !nombres["overrides/"+jarNombre] || !nombres["overrides/.neocreate/perfil-neocreate"] {
		t.Error(nombres)
	}
}

func TestExtraerNoSaleDelDestino(t *testing.T) {
	d := t.TempDir()
	z := filepath.Join(d, "m.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	w.Create("../fuera.txt")
	w.Close()
	f.Close()
	if err := extraer(z, filepath.Join(d, "dst")); err == nil {
		t.Error("debió rechazar ../")
	}
}

func TestRutaSegura(t *testing.T) {
	for p, want := range map[string]bool{"/a/b.jar": true, "C:/ProgramData/x.jar": true, "/a b/x.jar": false, "C:/Users/José/x.jar": false, "": false, "/a\tb": false} {
		if got := rutaSegura(p); got != want {
			t.Errorf("%q: %v", p, got)
		}
	}
}

// Una rama por caso, con el SO y el sistema de archivos inyectados.
func TestRutaAgenteRamas(t *testing.T) {
	copias := map[string]string{}
	copiaOK := func(src, dst string) error { copias[dst] = src; return nil }
	copiaMal := func(string, string) error { return os.ErrPermission }
	corta := func(r string) func(string) string { return func(string) string { return r } }
	wjar := `C:\Users\José Luis\AppData\Roaming\.neocreate\` + jarNombre
	casos := []struct {
		nombre, jar string
		e           entornoAgente
		ruta        string
		avisa       bool
	}{
		{"linux segura", "/home/u/" + jarNombre, entornoAgente{goos: "linux"}, "/home/u/" + jarNombre, false},
		{"windows segura, barras", `C:\Users\ana\.neocreate\` + jarNombre, entornoAgente{goos: "windows"}, "C:/Users/ana/.neocreate/" + jarNombre, false},
		{"windows espacios -> 8.3", wjar, entornoAgente{goos: "windows", corta: corta(`C:\Users\JOSLUI~1\AppData\Roaming\.neocreate\` + jarNombre)}, "C:/Users/JOSLUI~1/AppData/Roaming/.neocreate/" + jarNombre, true},
		{"windows 8.3 con espacios se rechaza -> ProgramData", wjar, entornoAgente{goos: "windows", corta: corta(`C:\Mi carpeta\x.jar`), programData: `C:\ProgramData`, copiar: copiaOK}, "C:/ProgramData/NeoCreate/" + jarNombre, true},
		{"windows sin 8.3 -> ProgramData", wjar, entornoAgente{goos: "windows", corta: corta(""), programData: `C:\ProgramData\`, copiar: copiaOK}, "C:/ProgramData/NeoCreate/" + jarNombre, true},
		{"windows 8.3 no ASCII -> ProgramData", wjar, entornoAgente{goos: "windows", corta: corta(`C:\Usuarios\José\x.jar`), programData: `C:\ProgramData`, copiar: copiaOK}, "C:/ProgramData/NeoCreate/" + jarNombre, true},
		{"windows ProgramData con espacio -> relativa", wjar, entornoAgente{goos: "windows", corta: corta(""), programData: `D:\Datos Programa`, copiar: copiaOK}, jarNombre, true},
		{"windows ProgramData vacío -> relativa", wjar, entornoAgente{goos: "windows", corta: corta(""), copiar: copiaOK}, jarNombre, true},
		{"windows no se puede escribir -> relativa", wjar, entornoAgente{goos: "windows", corta: corta(""), programData: `C:\ProgramData`, copiar: copiaMal}, jarNombre, true},
		{"windows solo no ASCII (sin espacios)", `C:\Users\José\x\` + jarNombre, entornoAgente{goos: "windows", corta: corta(""), programData: `C:\ProgramData`, copiar: copiaOK}, "C:/ProgramData/NeoCreate/" + jarNombre, true},
		{"linux espacios -> ~/.neocreate-agente", "/home/u v/" + jarNombre, entornoAgente{goos: "linux", casa: "/home/ana", copiar: copiaOK}, "/home/ana/.neocreate-agente/" + jarNombre, true},
		{"mac no ASCII -> copia", "/Users/ana/Música/" + jarNombre, entornoAgente{goos: "darwin", casa: "/Users/ana", copiar: copiaOK}, "/Users/ana/.neocreate-agente/" + jarNombre, true},
		{"linux casa con espacios -> relativa", "/home/u v/" + jarNombre, entornoAgente{goos: "linux", casa: "/home/ana maría", copiar: copiaOK}, jarNombre, true},
		{"linux casa no ASCII -> relativa", "/home/u v/" + jarNombre, entornoAgente{goos: "linux", casa: "/home/maría", copiar: copiaOK}, jarNombre, true},
		{"linux copia falla -> relativa", "/home/u v/" + jarNombre, entornoAgente{goos: "linux", casa: "/home/ana", copiar: copiaMal}, jarNombre, true},
	}
	for _, c := range casos {
		ruta, av := rutaAgente(c.jar, c.e)
		if ruta != c.ruta || (av != "") != c.avisa {
			t.Errorf("%s: ruta %q aviso %q", c.nombre, ruta, av)
		}
	}
	if len(copias) == 0 {
		t.Error("nunca copió")
	}
}

func TestCopiarSiCambia(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "o.jar"), filepath.Join(d, "x", "y", "d.jar")
	os.WriteFile(src, []byte("uno"), 0o644)
	if err := copiarSiCambia(src, dst); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(src, []byte("dos"), 0o644)
	if err := copiarSiCambia(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "dos" {
		t.Error(string(b))
	}
	if m, _ := filepath.Glob(dst + ".tmp*"); len(m) != 0 {
		t.Error("quedó un tmp", m)
	}
}

func TestMarcador(t *testing.T) {
	d := t.TempDir()
	if err := marcarPerfil(filepath.Join(d, "gd")); err != nil || !existe(filepath.Join(d, "gd", ".neocreate", "perfil-neocreate")) {
		t.Error("sin marcador", err)
	}
}

func TestJSONConBOMYAtomico(t *testing.T) {
	f := filepath.Join(t.TempDir(), "launcher_profiles.json")
	os.WriteFile(f, []byte("\xef\xbb\xbf{\"profiles\":{}}"), 0o644)
	m, err := leerJSON(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := guardarJSON(f, m); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); strings.HasPrefix(string(b), "\xef\xbb\xbf") {
		t.Error("conservó el BOM")
	}
	if m, _ := filepath.Glob(f + ".tmp*"); len(m) != 0 {
		t.Error("quedó un tmp", m)
	}
}

func TestPonerIniRobusto(t *testing.T) {
	kv := [][2]string{{"JvmArgs", "-javaagent:/j.jar"}, {"name", "NeoCreate"}}
	casos := map[string]string{
		"vacío":               "",
		"BOM y líneas vacías": "\ufeff\n\n[General]\nJvmArgs=viejo\nlastLaunchTime=5\n",
		"sin [General]":       "lastLaunchTime=5\n[Otra]\nJvmArgs=ajeno\n",
		"CRLF":                "[General]\r\nJvmArgs=viejo\r\nname=x\r\n",
	}
	for n, in := range casos {
		out := ponerIni(in, kv)
		if !strings.HasPrefix(out, "[General]\n") || strings.Count(out, "[General]") != 1 || strings.Count(out, "JvmArgs=-javaagent:/j.jar") != 1 || strings.Count(out, "name=NeoCreate") != 1 || strings.Contains(out, "\r") || strings.Contains(out, "\ufeff") {
			t.Errorf("%s:\n%s", n, out)
		}
		if ponerIni(out, kv) != out {
			t.Errorf("%s: no es idempotente", n)
		}
	}
	if o := ponerIni("lastLaunchTime=5\n[Otra]\nJvmArgs=ajeno\n", kv); !strings.Contains(o, "JvmArgs=ajeno") || !strings.Contains(o, "lastLaunchTime=5") {
		t.Error("tocó otra sección o perdió claves:\n" + o)
	}
}

func TestParcheCFClaveAusente(t *testing.T) {
	f := filepath.Join(t.TempDir(), "minecraftinstance.json")
	os.WriteFile(f, []byte(`{"name":"NeoCreate"}`), 0o644)
	if pres, err := parcharCF(f, "-javaagent:/j.jar", 8, t0); err != nil || pres {
		t.Error(pres, err)
	}
	if m, _ := leerJSON(f); m["javaArgsOverride"] != "-javaagent:/j.jar" {
		t.Error(m)
	}
}

func TestEscritorio(t *testing.T) {
	h := t.TempDir()
	if escritorio(h) != h {
		t.Error("sin carpetas debe caer a la personal")
	}
	os.MkdirAll(filepath.Join(h, "OneDrive", "Escritorio"), 0o755)
	if got := escritorio(h); got != filepath.Join(h, "OneDrive", "Escritorio") {
		t.Error(got)
	}
	os.MkdirAll(filepath.Join(h, "Desktop"), 0o755)
	if got := escritorio(h); got != filepath.Join(h, "Desktop") {
		t.Error(got)
	}
}

func TestNeoforgeInstalado(t *testing.T) {
	mc := t.TempDir()
	v := "21.1.269"
	if neoforgeInstalado(mc, v) {
		t.Error("vacío")
	}
	j := filepath.Join(mc, "versions", "neoforge-"+v, "neoforge-"+v+".json")
	os.MkdirAll(filepath.Dir(j), 0o755)
	os.WriteFile(j, []byte(`{"arguments":{"game":["--fml.mcVersion","1.21.1","--fml.neoFormVersion","20240808.144430"]}}`), 0o644)
	if neoforgeInstalado(mc, v) {
		t.Error("solo el json (instalación a medias) no cuenta")
	}
	poner := func(f string) {
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("x"), 0o644)
	}
	poner(filepath.Join(mc, "libraries", "net", "neoforged", "neoforge", v, "neoforge-"+v+"-client.jar"))
	cl := filepath.Join(mc, "libraries", "net", "minecraft", "client", "1.21.1-20240808.144430")
	poner(filepath.Join(cl, "client-1.21.1-20240808.144430-srg.jar"))
	if neoforgeInstalado(mc, v) {
		t.Error("sin client-extra (el caso del crash: FML no encuentra minecraft) no cuenta")
	}
	poner(filepath.Join(cl, "client-1.21.1-20240808.144430-extra.jar"))
	if !neoforgeInstalado(mc, v) {
		t.Error("completa")
	}
}

func TestHTMLVentana(t *testing.T) {
	h := htmlVentana()
	if strings.Contains(h, "{{") || !strings.Contains(h, "data:image/svg+xml;base64,") || !strings.Contains(h, "data:image/png;base64,") {
		t.Error("faltan recursos en la página")
	}
	if strings.Contains(strings.ToLower(h), "supercreate") || regexp.MustCompile(`(?i)(src|href)\s*=\s*["']?https?:|url\(\s*["']?https?:|@import`).MatchString(h) {
		t.Error("la página nombra a SuperCreate o usa recursos de internet")
	}
	for _, f := range []string{"nc_inicio", "nc_instalar", "nc_responder", "nc_desinstalar", "evento("} {
		if !strings.Contains(h, f) {
			t.Error("falta", f)
		}
	}
	if out := os.Getenv("NC_HTML_OUT"); out != "" { // para capturas: NC_HTML_OUT=/ruta/x.html go test -run HTML
		os.WriteFile(out, []byte(h), 0o644)
	}
}

// Perfil tal como lo deja el instalador de NeoForge 21.1.x (claves verificadas en su ClientInstall).
const perfilNF = `{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269","icon":"data:image/png;base64,AAAB"}`

func TestQuitarPerfilNeoForge(t *testing.T) {
	casos := []struct {
		nombre, perfiles string
		quitado, avisa   bool
		quedan           []string
	}{
		{"recién creado", `{"NeoForge":` + perfilNF + `,"abc123":{"name":"Mi survival","type":"custom","lastVersionId":"1.21.1"}}`, true, false, []string{"abc123"}},
		{"con fechas que agrega el launcher", `{"NeoForge":{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269","created":"x","lastUsed":"y"}}`, true, false, nil},
		{"con carpeta propia: se deja", `{"NeoForge":{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269","gameDir":"C:/mods"}}`, false, true, []string{"NeoForge"}},
		{"con argumentos: se deja", `{"NeoForge":{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269","javaArgs":"-Xmx8G"}}`, false, true, []string{"NeoForge"}},
		{"renombrado: se deja", `{"NeoForge":{"name":"Mi NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269"}}`, false, true, []string{"NeoForge"}},
		{"otra versión de NeoForge: no es el nuestro", `{"NeoForge":{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.100"}}`, false, false, []string{"NeoForge"}},
		{"perfil del jugador llamado NeoForge (clave aleatoria)", `{"f00d":{"name":"NeoForge","type":"custom","lastVersionId":"neoforge-21.1.269"}}`, false, false, []string{"f00d"}},
		{"el de NeoCreate nunca", `{"neocreate":{"name":"NeoCreate","type":"custom","lastVersionId":"neoforge-21.1.269"}}`, false, false, []string{"neocreate"}},
		{"sin perfiles", `{}`, false, false, nil},
	}
	for _, c := range casos {
		var m map[string]any
		if err := json.Unmarshal([]byte(`{"profiles":`+c.perfiles+`}`), &m); err != nil {
			t.Fatal(c.nombre, err)
		}
		q, av := quitarPerfilNeoForge(m, "21.1.269")
		if q != c.quitado || (av != "") != c.avisa {
			t.Errorf("%s: quitado=%v aviso=%q", c.nombre, q, av)
		}
		var quedan []string
		for k := range m["profiles"].(map[string]any) {
			quedan = append(quedan, k)
		}
		if !reflect.DeepEqual(quedan, c.quedan) {
			t.Errorf("%s: quedan %v, quería %v", c.nombre, quedan, c.quedan)
		}
	}
}

func TestIconoPerfil(t *testing.T) {
	m := map[string]any{}
	aplicarPerfil(m, "/gd", "21.1.269", "-Xmx4G", t0)
	ic, _ := m["profiles"].(map[string]any)["neocreate"].(map[string]any)["icon"].(string)
	b64, ok := strings.CutPrefix(ic, "data:image/png;base64,")
	if !ok {
		t.Fatalf("icono: %.40q", ic)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Errorf("el icono debe ser un PNG de 128x128: %v %v", err, img.Bounds())
	}
}

// Flujo completo del launcher oficial con NeoForge ya instalado (sin red): un solo perfil, con icono, en los dos archivos.
func TestOficialUnSoloPerfil(t *testing.T) {
	h := casaTemporal(t)
	c := prepararFlujo(t, h)
	mc := carpetaOficial()
	ajeno := `"abc":{"name":"Mi survival","type":"custom","lastVersionId":"1.21.1","gameDir":"/x"}`
	escribir(t, filepath.Join(mc, "launcher_profiles.json"), `{"profiles":{"NeoForge":`+perfilNF+`,`+ajeno+`},"version":3}`)
	escribir(t, filepath.Join(mc, "launcher_profiles_microsoft_store.json"), `{"profiles":{"NeoForge":`+perfilNF+`}}`)

	if err := instalar(c, "oficial"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"launcher_profiles.json", "launcher_profiles_microsoft_store.json"} {
		m, err := leerJSON(filepath.Join(mc, f))
		if err != nil {
			t.Fatal(err)
		}
		p := m["profiles"].(map[string]any)
		if p["NeoForge"] != nil {
			t.Errorf("%s: quedó el perfil NeoForge", f)
		}
		sc, _ := p["neocreate"].(map[string]any)
		if sc == nil || sc["icon"] != iconoPerfil || !strings.Contains(sc["javaArgs"].(string), "-Xmx5G") {
			t.Errorf("%s: perfil NeoCreate mal: %v", f, sc)
		}
		if bak, _ := filepath.Glob(filepath.Join(mc, f+".bak-neocreate-*")); len(bak) != 1 {
			t.Errorf("%s: respaldo %v", f, bak)
		}
	}
	m, _ := leerJSON(filepath.Join(mc, "launcher_profiles.json"))
	if p := m["profiles"].(map[string]any); p["abc"] == nil || len(p) != 2 {
		t.Errorf("perfiles finales: %v", p)
	}
	if res.Launcher == "" || len(res.Pasos) == 0 {
		t.Errorf("resultado vacío: %+v", res)
	}
}

type silencio struct{}

func (silencio) linea(string, string)  {}
func (silencio) plan(...string)        {}
func (silencio) etapa(string)          {}
func (silencio) progreso(int64, int64) {}
func (silencio) detalle(string)        {}
func (silencio) confirmar(string) bool { return true }
func (silencio) carpeta(string) string { return "" }

func ponerIP(t *testing.T, ip string) {
	antes := servidorIP
	servidorIP = ip
	t.Cleanup(func() { servidorIP = antes })
}

func TestServidorEnLista(t *testing.T) {
	ponerIP(t, "servidor.prueba:25565")
	// Lista previa del jugador con etiquetas extra (icono, texturas) que deben sobrevivir.
	previo := []etiqueta{{9, "servers", lista{10, []any{
		[]etiqueta{{8, "name", "Otro"}, {8, "ip", "mc.ejemplo.com"}, {8, "icon", "AAAA"}, {1, "acceptTextures", byte(1)}},
	}}}}
	var w bytes.Buffer
	w.WriteByte(10)
	escribirCadena(&w, "")
	escribirValor(&w, 10, previo)

	nuevo, err := agregarServidor(w.Bytes())
	if err != nil || nuevo == nil {
		t.Fatalf("agregar: %v", err)
	}
	if !bytes.Contains(nuevo, []byte(servidorIP)) || !bytes.Contains(nuevo, []byte("mc.ejemplo.com")) || !bytes.Contains(nuevo, []byte("acceptTextures")) {
		t.Fatal("perdió entradas o no agregó la nueva")
	}
	if otra, err := agregarServidor(nuevo); err != nil || otra != nil {
		t.Fatalf("no es idempotente: %v", err)
	}
	if _, err := agregarServidor([]byte{1, 2, 3}); err == nil {
		t.Fatal("aceptó un archivo corrupto")
	}

	d := t.TempDir()
	if err := ponerServidor(d); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "servers.dat"))
	if !bytes.Contains(b, []byte(servidorIP)) {
		t.Fatal("no creó servers.dat")
	}
	if err := ponerServidor(d); err != nil || existe(filepath.Join(d, "servers.dat.bak-neocreate")) {
		t.Fatal("segunda vez no debería tocar nada")
	}
}

// Sin dirección definida no se crea ni se toca servers.dat, y la instalación termina bien y sin avisos.
func TestServidorPorDefinir(t *testing.T) {
	ponerIP(t, direccionPendiente)
	c := prepararFlujo(t, casaTemporal(t))
	escribir(t, filepath.Join(carpetaOficial(), "launcher_profiles.json"), `{"profiles":{}}`)
	dat := filepath.Join(gameDirPropio(), "servers.dat")
	for _, previo := range []string{"", "lista del jugador, ni siquiera se lee"} {
		if previo != "" {
			escribir(t, dat, previo)
		}
		for _, l := range []string{"oficial", "prism"} {
			if err := instalar(c, l); err != nil {
				t.Fatal(l, err)
			}
			if len(res.Avisos) != 0 || len(res.Pasos) == 0 {
				t.Errorf("%s: %+v", l, res)
			}
		}
		if b, _ := os.ReadFile(dat); string(b) != previo {
			t.Errorf("tocó servers.dat: %q", b)
		}
		if existe(dat+".bak-neocreate") || existe(filepath.Join(dirInstanciasPrism(), "NeoCreate", "minecraft", "servers.dat")) {
			t.Error("creó archivos de la lista de servidores")
		}
	}
	if !existe(filepath.Join(gameDirPropio(), ".neocreate", "perfil-neocreate")) {
		t.Error("lo demás debe funcionar: falta el marcador del perfil")
	}
}

// Con la dirección definida, el mismo flujo sí la agrega.
func TestServidorDefinidoEnElFlujo(t *testing.T) {
	ponerIP(t, "servidor.prueba:25565")
	c := prepararFlujo(t, casaTemporal(t))
	escribir(t, filepath.Join(carpetaOficial(), "launcher_profiles.json"), `{"profiles":{}}`)
	if err := instalar(c, "oficial"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(gameDirPropio(), "servers.dat")); !bytes.Contains(b, []byte(servidorIP)) {
		t.Error("no agregó el servidor")
	}
}

// Ruta relativa -> contenido de todo lo que hay bajo raiz.
func arbol(t *testing.T, raiz string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(raiz, p)
		if d.IsDir() {
			m[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		m[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// NeoCreate y SuperCreate en el mismo equipo: instalar (en todos los launchers) y desinstalar NeoCreate deja intacto todo
// lo de SuperCreate, y nada de lo que crea NeoCreate lleva un nombre que SuperCreate reconozca como suyo.
func TestConvivenciaConSuperCreate(t *testing.T) {
	ponerIP(t, "servidor.prueba:25565")
	h := casaTemporal(t)
	tmp := filepath.Join(h, "tmp")
	os.MkdirAll(tmp, 0o755)
	for _, k := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(k, tmp)
	}
	c := prepararFlujo(t, h)
	mc := carpetaOficial()
	perfilSC := `{"name":"SuperCreate","type":"custom","lastVersionId":"neoforge-21.1.268","gameDir":"x/.supercreate","javaArgs":"-javaagent:x/supercreate-actualizador.jar","icon":"data:,"}`
	perfiles := []string{filepath.Join(mc, "launcher_profiles.json"), filepath.Join(mc, "launcher_profiles_microsoft_store.json")}
	for _, f := range perfiles {
		escribir(t, f, `{"profiles":{"supercreate":`+perfilSC+`}}`)
		escribir(t, f+".bak-supercreate-20260101-000000", "respaldo")
	}
	hermana := func(p string) string { // misma carpeta que usa NeoCreate, con el nombre de SuperCreate
		return strings.NewReplacer("neocreate", "supercreate", "NeoCreate", "SuperCreate").Replace(p)
	}
	for _, d := range []string{gameDirPropio(), filepath.Join(dirInstanciasPrism(), "NeoCreate", "minecraft")} {
		d = hermana(d)
		escribir(t, filepath.Join(d, "supercreate-actualizador.jar"), "jar SC")
		escribir(t, filepath.Join(d, ".supercreate-actualizador.json"), "{}")
		escribir(t, filepath.Join(d, ".supercreate", "perfil-supercreate"), "marca")
		escribir(t, filepath.Join(d, "servers.dat"), "lista SC")
		escribir(t, filepath.Join(d, "mods", "a.jar"), "mod")
	}
	escribir(t, filepath.Join(dirInstanciasPrism(), "SuperCreate", "instance.cfg"), "[General]\nname=SuperCreate\n")
	escribir(t, filepath.Join(dirCurseForge(), "SuperCreate", "minecraftinstance.json"), `{"name":"SuperCreate","javaArgsOverride":"-javaagent:sc.jar"}`)
	escribir(t, filepath.Join(h, "ProgramData", "SuperCreate", "supercreate-actualizador.jar"), "jar SC")
	escribir(t, filepath.Join(h, "AppData", "Local", "SuperCreate", "WebView2", "cache"), "cache")
	escribir(t, filepath.Join(h, ".supercreate-agente", "supercreate-actualizador.jar"), "jar SC")
	escribir(t, filepath.Join(h, "SuperCreate-CurseForge.zip"), "zip SC")

	antes := arbol(t, h)
	revisar := func(fase string) {
		t.Helper()
		ahora := arbol(t, h)
		for p, v := range antes {
			if strings.HasSuffix(p, "launcher_profiles.json") || strings.HasSuffix(p, "launcher_profiles_microsoft_store.json") {
				continue // archivo compartido: se compara abajo, perfil por perfil
			}
			if w, ok := ahora[p]; !ok || w != v {
				t.Errorf("%s: cambió %s", fase, p)
			}
		}
		for p := range ahora {
			if _, ya := antes[p]; !ya && strings.Contains(strings.ToLower(p), "supercreate") {
				t.Errorf("%s: creó %s, que SuperCreate tomaría por suyo", fase, p)
			}
		}
		var quiere map[string]any
		json.Unmarshal([]byte(perfilSC), &quiere)
		for _, f := range perfiles {
			m, err := leerJSON(f)
			if err != nil {
				t.Fatal(err)
			}
			if got := m["profiles"].(map[string]any)["supercreate"]; !reflect.DeepEqual(got, quiere) {
				t.Errorf("%s: cambió el perfil de SuperCreate en %s: %v", fase, filepath.Base(f), got)
			}
		}
	}
	for _, l := range []string{"oficial", "prism", "curseforge"} {
		if err := instalar(c, l); err != nil {
			t.Fatal(l, err)
		}
		revisar("instalar " + l)
	}
	if !existe(filepath.Join(h, "NeoCreate-CurseForge.zip")) {
		t.Error("la instancia SuperCreate de CurseForge no debe contar como NeoCreate: debía crear el zip")
	}
	// Ya importada en CurseForge: se parcha solo la de NeoCreate.
	cf := filepath.Join(dirCurseForge(), "NeoCreate", "minecraftinstance.json")
	escribir(t, cf, `{"name":"NeoCreate","javaArgsOverride":null}`)
	if err := instalar(c, "curseforge"); err != nil {
		t.Fatal(err)
	}
	if m, _ := leerJSON(cf); !strings.Contains(m["javaArgsOverride"].(string), jarNombre) {
		t.Error("no parchó la instancia NeoCreate")
	}
	if res.Falta || !existe(filepath.Join(dirCurseForge(), "NeoCreate", "servers.dat")) {
		t.Error("la segunda pasada debe terminar y dejar el servidor en la lista")
	}
	revisar("parchar curseforge")

	if err := desinstalar(); err != nil {
		t.Fatal(err)
	}
	revisar("desinstalar")
	for _, f := range perfiles {
		if m, _ := leerJSON(f); m["profiles"].(map[string]any)["neocreate"] != nil {
			t.Error("quedó el perfil NeoCreate en " + f)
		}
	}
}
