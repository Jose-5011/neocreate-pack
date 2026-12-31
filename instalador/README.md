# Instalador de NeoCreate

Ejecutable sin dependencias (Go, sin cgo) que deja listo el perfil del pack: instala NeoForge, crea el perfil y coloca la lanzadera (`-javaagent`), que baja los mods en el primer "Jugar". Lee `cliente.json` de GitHub.

Launchers: oficial (perfil completo), Prism (instancia), CurseForge (parcha una instancia "NeoCreate" o genera el zip para importar) y "otra carpeta" (muestra el argumento de Java a pegar).

## Uso
- **Windows**: doble clic a `NeoCreate-Instalador.exe`. Abre una ventana (WebView2, el motor de Edge que ya trae Windows 10/11) con los pasos Bienvenida → Launcher → Opciones (memoria) → Instalación → Listo. Si el equipo no tiene WebView2, avisa con un cuadro de diálogo y ofrece seguir en modo texto o abrir la página de descarga de Microsoft.
- **Mac/Linux**, o Windows con `--consola`: la versión de texto de siempre.
- `--desinstalar`: quita el perfil NeoCreate del launcher oficial (respalda y dice qué carpetas borrar a mano). En la ventana es el enlace "Desinstalar" del pie.
- Pruebas/soporte: `--launcher oficial|prism|curseforge|otra --si --lanzadera <jar> --cliente <cliente.json> --carpeta <dir> --ram <GB>`. En Windows, `--launcher`, `--si`, `--desinstalar` o `--consola` usan la consola (se abre una propia; si la salida está redirigida a un archivo, se respeta).

## Código
- `main.go`: flujo (rutas, NeoForge, lanzadera, los cuatro launchers, desinstalar). Solo habla con un `reportero` (`reporte.go`): `consola` en texto, `gui` en la ventana (`gui_windows.go` + `gui.html`). `gui.html` trae una vista previa con datos de ejemplo (`#pantalla=launcher|opciones|instalando|listo|error|confirmar`); para verla con el arte puesto: `NC_HTML_OUT=/ruta/vista.html go test -run HTML .` y abrir ese archivo. En `capturas/` están las pantallas.
- `perfil.go`: edición pura de archivos de launchers (probada en `instalador_test.go`).
- `red.go`: descargas, Java portátil, reparación del Minecraft base.
- `arte/`: arte original en SVG (logo y cabecera) e icono 128 px del perfil. `herramientas/arte/` (módulo aparte) rasteriza los PNG.
- `winres/`: icono, manifiesto (DPI por monitor, Common Controls v6, sin elevación) y datos de versión del .exe; `rsrc_windows_amd64.syso` se genera con
  `cd winres && go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --out ../rsrc` (y luego borrar el `_386.syso`).

## Logo
Es el logo C (engranaje de píxeles con gota). Original en `../logos/`; aquí hay copias en `arte/logo.svg` (la que se usa) y `arte/logo-horizontal.svg` (con el nombre, para el README o la web; el programa no la usa). Para cambiarlo:
1. Reemplaza `arte/logo.svg`: `viewBox="0 0 512 512"`, fondo transparente, sin texto, filtros ni CSS (el rasterizador, oksvg, solo entiende formas, trazos y degradados). Se reduce con vecino más cercano porque es pixel art de 32x32 celdas; si el nuevo no lo es, usa `xdraw.CatmullRom` en `herramientas/arte/main.go` y quita `image-rendering:pixelated` de `header .marca img` en `gui.html`.
2. Regenera los PNG: `cd herramientas/arte && go run .` → `arte/icono-128.png` (perfil del launcher), `winres/icon.png` (256 px, también es el logo de la ventana) e `icon64/48/32/16.png`. Deja una vista previa en `dist/captura-icono.png`.
3. Regenera el icono del .exe: `cd winres && go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --out ../rsrc` y borra `../rsrc_windows_386.syso`.
4. Corre las pruebas y vuelve a compilar.

La cabecera (`arte/cabecera.svg`) no lleva el logo: lo pone `gui.html` encima.

## Detalles
- Launcher oficial: **un solo perfil**. Tras el instalador de NeoForge se quita el perfil `NeoForge` que él agrega (clave y nombre "NeoForge", tipo custom, `lastVersionId` = `neoforge-<ver>` y solo las claves que pone él o el launcher). Si el jugador lo personalizó (carpeta, argumentos, nombre) se deja y se avisa; los perfiles con clave aleatoria (los que crea el jugador) nunca se tocan. Se hace en `launcher_profiles.json` y, si existe, en `launcher_profiles_microsoft_store.json` (el de la app de la Store, donde NeoForge también escribe), con respaldo `.bak-neocreate-*`.
- El perfil NeoCreate lleva icono propio (`"icon": "data:image/png;base64,..."`, PNG 128x128 de `arte/icono-128.png`, embebido).
- `-javaagent`: solo se usa la ruta del jar tal cual si es ASCII y sin espacios (el launcher oficial parte los argumentos por espacios y una JVM que no resuelve el agente muere sin log). Si no: ruta corta 8.3, copia en `%ProgramData%\NeoCreate\` (Windows) o `~/.neocreate-agente/` (Mac/Linux), y como último recurso ruta relativa con aviso.
- Linux/Mac: con doble clic (sin terminal) se vuelve a abrir en un emulador de terminal (`so_otros.go`); si no hay ninguno, avisa y sale en vez de repetir la pregunta.
- **Dirección del servidor: pendiente.** Vive en un solo lugar, `servidorIP` en `servidores.go`, y ahora vale el marcador `POR-DEFINIR`: mientras sea así no se crea ni se toca `servers.dat` y todo lo demás funciona. Al ponerla (`var servidorIP = "host:puerto"`) y recompilar, "NeoCreate" se agrega al principio de `servers.dat` de los perfiles que crea (oficial y Prism), solo si esa dirección no está ya; conserva el resto de la lista (respaldo `servers.dat.bak-neocreate`).
- **Convive con SuperCreate** en el mismo equipo: perfil, carpetas, respaldos, caché, instancias y jar llevan otro nombre. Lo comprueba `TestConvivenciaConSuperCreate`.
- Crea `.neocreate/perfil-neocreate` en la carpeta de juego de los perfiles que crea (oficial, Prism, zip de CurseForge); el actualizador solo aparta mods ajenos donde existe.
- CurseForge: `javaArgsOverride` no está verificado en vivo; si la clave no existía, el instalador avisa y dice dónde pegar el argumento.
- En Windows, java y tasklist se lanzan sin ventana (`CREATE_NO_WINDOW`). WebView2 guarda su caché en `%LOCALAPPDATA%\NeoCreate\WebView2`.

## Compilar
Con Go 1.24 o posterior. Las pruebas usan carpetas temporales: no tocan los launchers del equipo.
```
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/NeoCreate-Instalador.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/NeoCreate-Instalador-linux .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/NeoCreate-Instalador-mac-arm64 .
go test ./... && go vet ./... && GOOS=windows go vet ./...
```

## Firma y SmartScreen
El .exe no está firmado: Windows SmartScreen mostrará "Windows protegió su PC / Editor desconocido" (Más información → Ejecutar de todas formas). Opciones sin costo: publicar el SHA-256 junto a la descarga, distribuirlo también dentro de un .zip desde los Releases de GitHub, y la reputación de SmartScreen sube sola con las descargas. Para quitar el aviso de verdad hace falta firmar (certificado de firma de código OV/EV, Azure Trusted Signing, o SignPath Foundation, que firma gratis proyectos de código abierto).
