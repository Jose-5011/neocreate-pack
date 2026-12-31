package main

// Presentación separada de la lógica: el flujo de instalación solo habla con un "reportero"; la consola y la ventana
// gráfica (Windows) son dos implementaciones del mismo.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type reportero interface {
	linea(tipo, s string)        // tipo: titulo | ok | aviso | info
	plan(pasos ...string)        // pasos que se van a ver (barra de progreso y lista con ✓)
	etapa(paso string)           // empieza un paso del plan (los anteriores quedan hechos)
	progreso(hecho, total int64) // avance de una descarga del paso actual; total 0 = terminó
	detalle(s string)            // salida en vivo (instalador de NeoForge); no se registra en el log
	confirmar(msg string) bool   // pide al jugador que haga algo (cerrar el launcher); false = canceló
	carpeta(msg string) string   // pide una carpeta; "" = canceló
}

var rep reportero = consola{}

// Lo que se le muestra al jugador al terminar.
type resultado struct {
	Launcher  string   `json:"launcher"`
	Clave     string   `json:"clave"`
	Argumento string   `json:"argumento,omitempty"` // "otra": argumento de Java a pegar
	Pasos     []string `json:"pasos"`
	Falta     bool     `json:"falta,omitempty"` // el jugador debe hacer algo y volver (importar en CurseForge)
	Avisos    []string `json:"avisos"`
	Log       string   `json:"log"`
}

var res resultado

var errCancelado = errors.New("instalación cancelada")

func decir(tipo, s string) {
	logTxt.WriteString(time.Now().Format("15:04:05 ") + s + "\n")
	rep.linea(tipo, s)
}
func titulo(s string) { decir("titulo", s) }
func ok(s string)     { decir("ok", s) }
func info(s string)   { decir("info", s) }
func aviso(s string) {
	res.Avisos = append(res.Avisos, s)
	decir("aviso", s)
}

// Paleta de NeoCreate: brasa (títulos), pátina de cobre (bien) y cobre claro (avisos).
const (
	brasa  = "\x1b[38;2;255;122;31m"
	patina = "\x1b[38;2;111;207;176m"
	cobre  = "\x1b[38;2;214;138;71m"
)

type consola struct{}

func (consola) linea(tipo, s string) {
	color := ""
	switch tipo {
	case "titulo":
		color = brasa
	case "ok":
		color, s = patina, "  [OK] "+s
	case "aviso":
		color, s = cobre, "  [!] "+s
	case "error":
		color = cobre
	case "destacado":
		color = patina
	default:
		s = "  " + s
	}
	if colorOn && color != "" {
		s = color + s + "\x1b[0m"
	}
	fmt.Println(s)
}
func (consola) plan(...string) {}
func (consola) etapa(string)   {}
func (consola) detalle(string) {}
func (consola) progreso(hecho, total int64) {
	if total <= 0 {
		fmt.Print("\r      \r")
		return
	}
	fmt.Printf("\r  %d%%  ", hecho*100/total)
}
func (consola) confirmar(msg string) bool {
	consola{}.linea("aviso", msg)
	if *fSi {
		return true
	}
	preguntar("  Presiona Enter cuando esté listo... ")
	return true
}
func (consola) carpeta(msg string) string {
	return strings.Trim(strings.TrimSpace(preguntar("  "+msg+" ")), `"'`)
}
