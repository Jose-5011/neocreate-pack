package mx.neocreate.actualizador;

import java.io.*;
import java.net.URI;
import java.net.http.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.security.MessageDigest;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.regex.*;

/** Núcleo: sincroniza mods/resourcepacks/shaderpacks (y ajustes iniciales en config/ y options.txt) con cliente.json (misma lógica que actualizar.ps1) y muestra el progreso.
 *  Corre DENTRO del proceso del juego: aquí no se toca AWT/Swing jamás (ver Ventana). */
public final class Nucleo {
    static final Pattern RUTA = Pattern.compile("(mods|resourcepacks|shaderpacks)/(?!\\.\\.?$)[^/\\\\]+");
    /** Ajustes por defecto ("preservar"): se ponen solo si faltan y nunca se pisan ni se borran, para respetar lo que el jugador cambie. */
    static final Pattern INICIAL = Pattern.compile("options\\.txt|config(/(?!\\.\\.?(/|$))[A-Za-z0-9_. +-]+)+");
    static final String APAGADOS = "config/neocreate-mods-apagados.txt"; // lo escribe la pantalla del mod: un id de mod opcional por línea
    static final String ESTADO = ".neocreate-actualizador.json";
    static final String ESTADO_SUPER = ".supercreate-actualizador.json"; // pack hermano: si comparten perfil, lo que él registró no se quita ni se aparta
    static final boolean PRUEBAS = Boolean.getBoolean("neocreate.pruebas");
    static final long SIN_AVANCE_S = Long.getLong("neocreate.sinAvanceSeg", 60); // un archivo que no avanza en este tiempo se cancela (ajustable solo para pruebas)
    static final long SIN_AVANCE_NS = Duration.ofSeconds(SIN_AVANCE_S).toNanos();
    static final long PLAZO_GLOBAL_MS = Duration.ofMinutes(30).toMillis(); // pasado esto el juego sigue con lo que haya
    static final HttpClient HTTP = HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NORMAL).connectTimeout(Duration.ofSeconds(15)).build();
    static Path log;

    /** Lo invoca la lanzadera por reflexión. No lanza nada: el juego debe arrancar pase lo que pase. */
    public static void sincronizar(Path gameDir, String manifiesto) {
        try {
            log = gameDir.resolve(".neocreate/actualizador.log");
            Files.createDirectories(log.getParent());
            run(gameDir, manifiesto);
        } catch (Throwable t) {
            log("ERROR: " + t);
        }
    }

    static void run(Path dir, String manifiesto) throws Exception {
        @SuppressWarnings("unchecked") Map<String, Object> pack = (Map<String, Object>) Json.parse(manifiesto);
        String version = (String) pack.get("version");
        if (pack.get("servidor") instanceof Map<?, ?> sv && sv.get("ip") instanceof String ip && sv.get("nombre") instanceof String nom) {
            try { if (Servidores.poner(dir, nom, ip)) log("servidor " + ip + " agregado a la lista de Multijugador"); }
            catch (Throwable e) { log("no pude agregar el servidor a la lista: " + e); } // nunca detiene la actualización
        }
        Progreso v = new Progreso();
        try {
            sincronizar(dir, pack, version, v);
        } finally {
            v.cerrar(); // siempre: el proceso de la ventana no debe quedar vivo
        }
    }

    static void sincronizar(Path dir, Map<String, Object> pack, String version, Progreso v) throws Exception {
        v.poner("Revisando el pack " + version + "…", 0, false);

        // Aviso si el perfil no tiene el NeoForge que pide el pack
        String aviso = null;
        Matcher nf = Pattern.compile("--fml\\.neoForgeVersion (\\S+)").matcher(System.getProperty("sun.java.command", ""));
        if (nf.find() && !nf.group(1).equals(pack.get("neoforge"))) {
            aviso = "Este perfil tiene NeoForge " + nf.group(1) + "; el pack pide " + pack.get("neoforge") + ". Vuelve a correr el instalador.";
            log(aviso);
        }

        Map<String, Map<String, String>> quiero = new LinkedHashMap<>();
        List<Map<String, String>> iniciales = new ArrayList<>();
        for (Object o : (List<?>) pack.get("files")) {
            @SuppressWarnings("unchecked") Map<String, String> f = (Map<String, String>) o;
            if ("true".equals(f.get("preservar"))) { if (INICIAL.matcher(f.get("path")).matches()) iniciales.add(f); }
            else if (RUTA.matcher(f.get("path")).matches()) quiero.put(f.get("path"), f); // nunca escribir fuera de esas carpetas
        }

        Path estado = dir.resolve(ESTADO);
        List<String> viejos = null; // null = primera vez
        if (Files.exists(estado)) {
            viejos = new ArrayList<>();
            try {
                Object fs = ((Map<?, ?>) Json.parse(Files.readString(estado))).get("files");
                if (fs instanceof List<?> l) for (Object x : l) viejos.add((String) x);
                else if (fs instanceof String s) viejos.add(s);
            } catch (Exception e) { // estado ilegible: no borrar nada, pero tampoco tratarlo como primera vez
                log("estado ilegible (" + e + "); no se quita nada esta vez");
                viejos.clear();
            }
        }

        Set<String> apagados = new HashSet<>();
        try { for (String l : Files.readAllLines(dir.resolve(APAGADOS))) if (!l.isBlank()) apagados.add(l.strip()); } catch (IOException sinArchivo) { }

        List<Map<String, String>> pendientes = comparar(dir, quiero, iniciales, apagados);

        Set<String> deSuper = registradosPorSuper(dir);
        int quitados = 0;
        List<String> sobran = new ArrayList<>(); // ya no están en el pack pero no se dejaron borrar
        if (viejos != null) { // quitar solo lo que nosotros instalamos y ya no está en el pack
            for (String p : viejos) {
                if (quiero.containsKey(p) || !RUTA.matcher(p).matches()) continue;
                if (deSuper == null || deSuper.contains(p)) { log("no se quita " + p + ": puede ser de SuperCreate"); continue; }
                if (!Files.exists(dir.resolve(p)) && !Files.exists(dir.resolve(p + ".disabled"))) continue;
                if (quitar(dir, p)) quitados++; else sobran.add(p);
            }
        } else { // primera vez: jars ajenos
            quitados += primeraVez(dir, quiero, deSuper, v);
        }

        long limite = System.nanoTime() + PLAZO_GLOBAL_MS * 1_000_000L;
        int nuevos = bajarTodos(dir, pendientes, limite, v);

        // Repaso: si se cambió algo, se vuelve a comparar todo con el pack y se corrige lo que quedó mal
        List<Map<String, String>> mal = List.of();
        if (!pendientes.isEmpty() || quitados > 0 || !sobran.isEmpty()) {
            v.poner("Comprobando que todo quedó bien…", 100, false);
            for (Iterator<String> it = sobran.iterator(); it.hasNext(); ) if (quitar(dir, it.next())) { it.remove(); quitados++; }
            mal = comparar(dir, quiero, iniciales, apagados);
            if (!mal.isEmpty() && nuevos > 0 && System.nanoTime() < limite) { // si no bajó ni uno no hay red: no hacer esperar de más
                log("Repaso: " + mal.size() + " archivo(s) mal; se bajan otra vez");
                nuevos += bajarTodos(dir, mal, limite, v);
                mal = comparar(dir, quiero, iniciales, apagados);
            }
            log(mal.isEmpty() && sobran.isEmpty() ? "Repaso: todo bien" : "Repaso: siguen mal " + mal.stream().map(f -> f.get("path")).toList() + ", sin poder quitar " + sobran);
        }

        // Guardar qué instalamos (solo lo que de verdad quedó en disco)
        try {
            StringBuilder sb = new StringBuilder("{\"version\":\"" + esc(version) + "\",\"files\":[");
            String sep = "";
            for (String p : new TreeSet<>(quiero.keySet())) if (Files.exists(dir.resolve(p)) || Files.exists(dir.resolve(p + ".disabled"))) { sb.append(sep).append('"').append(esc(p)).append('"'); sep = ","; }
            for (String p : sobran) { sb.append(sep).append('"').append(esc(p)).append('"'); sep = ","; } // recordarlos para quitarlos la próxima vez
            Files.writeString(estado, sb.append("]}").toString());
        } catch (Throwable e) { log("no pude guardar el estado: " + e); }

        log("Pack " + version + ": " + nuevos + " nuevos, " + quitados + " quitados, " + mal.size() + " fallos");
        if (nuevos + quitados > 0) v.mostrar("Listo: " + nuevos + " nuevos, " + quitados + " quitados", 1500);
        if (aviso != null) v.mostrar(aviso, 3000);
        if (!mal.isEmpty()) v.mostrar(mal.size() + " archivos no se pudieron bajar; se usará lo que ya tenías", 3000);
    }

    /** Lo que falta o no coincide con el pack (y de paso apaga o enciende los opcionales). */
    static List<Map<String, String>> comparar(Path dir, Map<String, Map<String, String>> quiero, List<Map<String, String>> iniciales, Set<String> apagados) {
        List<Map<String, String>> pendientes = new ArrayList<>();
        for (Map<String, String> f : quiero.values()) {
            Path dst = dir.resolve(f.get("path"));
            Path off = dir.resolve(f.get("path") + ".disabled"); // FML solo carga *.jar
            if (f.get("opcional") != null && apagados.contains(f.get("opcional"))) { // apagado por el jugador: se guarda sin cargarlo, nunca se baja
                try { if (Files.exists(dst)) { Files.move(dst, off, StandardCopyOption.REPLACE_EXISTING); log("apagado " + f.get("path")); } }
                catch (Throwable e) { log("no pude apagar " + f.get("path") + ": " + e); }
                continue;
            }
            try {
                if (!Files.exists(dst) && Files.exists(off)) { // se volvió a encender: reusar el jar guardado si sigue siendo el bueno
                    if (hash(off, f.get("algo")).equalsIgnoreCase(f.get("hash"))) { Files.move(off, dst); log("encendido " + f.get("path")); }
                    else Files.delete(off);
                }
                if (!Files.exists(dst) || !hash(dst, f.get("algo")).equalsIgnoreCase(f.get("hash"))) pendientes.add(f);
            } catch (Throwable e) { // no se pudo leer (¿bloqueado?): se intenta bajar de nuevo
                log("no pude revisar " + f.get("path") + ": " + e);
                pendientes.add(f);
            }
        }

        for (Map<String, String> f : iniciales) if (!Files.exists(dir.resolve(f.get("path")))) pendientes.add(f);
        return pendientes;
    }

    static boolean quitar(Path dir, String p) {
        try {
            Files.deleteIfExists(dir.resolve(p));
            Files.deleteIfExists(dir.resolve(p + ".disabled"));
            log("quitado " + p);
            return true;
        } catch (Throwable e) { log("no pude quitar " + p + ": " + e); return false; }
    }

    /** Descargas: 4 en paralelo; un fallo no aborta los demás. Devuelve cuántas salieron bien. */
    static int bajarTodos(Path dir, List<Map<String, String>> pendientes, long limite, Progreso v) throws Exception {
        int total = pendientes.size(), nuevos = 0;
        List<String> fallos = Collections.synchronizedList(new ArrayList<>());
        if (total > 0) {
            v.poner("Bajando " + total + " archivo(s)…", 0, true);
            AtomicInteger iniciadas = new AtomicInteger(), hechas = new AtomicInteger(), buenas = new AtomicInteger();
            Set<Tarea> activas = ConcurrentHashMap.newKeySet();
            Set<String> terminadas = ConcurrentHashMap.newKeySet();
            ExecutorService pool = Executors.newFixedThreadPool(4, r -> { Thread t = new Thread(r, "neocreate-bajada"); t.setDaemon(true); return t; });
            ScheduledExecutorService perro = Executors.newSingleThreadScheduledExecutor(r -> { Thread t = new Thread(r, "neocreate-vigilante"); t.setDaemon(true); return t; });
            perro.scheduleWithFixedDelay(() -> {
                for (Tarea t : activas) if (System.nanoTime() - t.ultimo > SIN_AVANCE_NS) t.cancelar("sin avance en " + SIN_AVANCE_S + " s");
            }, 1, 1, TimeUnit.SECONDS);
            List<Future<?>> fs = new ArrayList<>();
            for (Map<String, String> f : pendientes) fs.add(pool.submit(() -> {
                String path = f.get("path");
                Tarea t = new Tarea();
                try {
                    int k = iniciadas.incrementAndGet();
                    v.poner("Bajando " + k + " de " + total + ": " + nombreCorto(path) + "…", hechas.get() * 100 / total, true);
                    activas.add(t);
                    Path dst = dir.resolve(path);
                    Files.createDirectories(dst.getParent());
                    for (int intento = 1; ; intento++) { // los CDN fallan a ratos: un tropiezo no debe dejar al jugador sin un mod
                        t.ultimo = System.nanoTime();
                        try { bajar(f.get("url"), dst, f.get("algo"), f.get("hash"), t); break; }
                        catch (IOException e) {
                            if (intento == 3 || t.cancelada || (buenas.get() == 0 && fallos.size() >= 8)) throw e; // 8 fallos y nada bueno: no hay red, no insistir
                            log("intento " + intento + " de " + path + ": " + e);
                            Thread.sleep(1500L * intento);
                        }
                    }
                    log("bajado " + path);
                    buenas.incrementAndGet();
                } catch (Throwable e) { // incluso Error: un hilo muerto dejaría la espera colgada
                    fallos.add(path);
                    log("FALLÓ " + path + ": " + e);
                } finally {
                    activas.remove(t);
                    terminadas.add(path);
                    int h = hechas.incrementAndGet();
                    v.poner("Bajando " + h + " de " + total + "…", h * 100 / total, true);
                }
            }));
            try {
                for (Future<?> f : fs) f.get(Math.max(1, (limite - System.nanoTime()) / 1_000_000L), TimeUnit.MILLISECONDS);
            } catch (TimeoutException e) {
                log("Plazo de " + PLAZO_GLOBAL_MS / 60_000 + " min agotado; el juego sigue con lo que haya");
                for (Tarea t : activas) t.cancelar("plazo global");
                for (Map<String, String> f : pendientes) if (!terminadas.contains(f.get("path")) && !fallos.contains(f.get("path"))) fallos.add(f.get("path"));
            } finally {
                pool.shutdownNow();
                perro.shutdownNow();
            }
            nuevos = buenas.get();
        }
        return nuevos;
    }

    /** Archivos que registró el actualizador de SuperCreate en este mismo perfil (vacío si no está). null = su estado no se pudo leer. */
    static Set<String> registradosPorSuper(Path dir) {
        Path p = dir.resolve(ESTADO_SUPER);
        if (!Files.exists(p)) return Set.of();
        try {
            Set<String> r = new HashSet<>();
            Object fs = ((Map<?, ?>) Json.parse(Files.readString(p))).get("files");
            if (fs instanceof String s) r.add(s); else for (Object x : (List<?>) fs) r.add((String) x);
            return r;
        } catch (Exception e) { log("estado de SuperCreate ilegible: " + e); return null; }
    }

    /** Sin estado previo: los jars ajenos solo se apartan (nunca se borran) si el instalador marcó este perfil como de NeoCreate. */
    static int primeraVez(Path dir, Map<String, Map<String, String>> quiero, Set<String> deSuper, Progreso v) {
        Path mods = dir.resolve("mods");
        if (!Files.isDirectory(mods)) return 0;
        if (deSuper == null) { log("estado de SuperCreate ilegible; no se aparta nada"); return 0; }
        List<Path> ajenos;
        try (var s = Files.list(mods)) {
            ajenos = s.filter(p -> p.toString().endsWith(".jar") && !quiero.containsKey("mods/" + p.getFileName()) && !deSuper.contains("mods/" + p.getFileName())).toList();
        } catch (Throwable e) { log("no pude listar mods/: " + e); return 0; }
        if (ajenos.isEmpty()) return 0;
        if (!Files.exists(dir.resolve(".neocreate/perfil-neocreate"))) { // perfil que no creó el instalador: puede ser del jugador
            for (Path p : ajenos) log("ajeno (no se toca, el perfil no tiene marcador del instalador): " + p.getFileName());
            return 0;
        }
        v.poner("Apartando " + ajenos.size() + " mod(s) que no son del pack…", 0, true);
        int n = 0;
        try {
            Path aparte = Files.createDirectories(mods.resolve("_desactivados_neocreate"));
            for (Path p : ajenos) {
                try {
                    Files.move(p, aparte.resolve(p.getFileName()), StandardCopyOption.REPLACE_EXISTING);
                    log("apartado " + p.getFileName() + " -> mods/_desactivados_neocreate/");
                    n++;
                } catch (Throwable e) { log("no pude apartar " + p.getFileName() + ": " + e); }
            }
        } catch (Throwable e) { log("no pude crear _desactivados_neocreate: " + e); }
        return n;
    }

    static String nombreCorto(String path) {
        String n = path.substring(path.indexOf('/') + 1).replaceFirst("\\.[^.]+$", "");
        String corto = n.replaceFirst("[-_+ ]v?\\d.*$", "");
        return corto.isEmpty() ? n : corto;
    }

    /** Estado de una descarga, para que el vigilante pueda cancelarla cerrando su stream. */
    static final class Tarea {
        volatile long ultimo = System.nanoTime();
        volatile boolean cancelada;
        volatile Closeable abierto;

        void cancelar(String motivo) {
            if (cancelada) return;
            cancelada = true;
            log("cancelada una descarga: " + motivo);
            try { Closeable c = abierto; if (c != null) c.close(); } catch (Throwable ignorado) { }
        }
    }

    static void bajar(String url, Path dst, String algo, String hash, Tarea t) throws Exception {
        Path part = dst.resolveSibling(dst.getFileName() + ".part");
        try {
            MessageDigest md = MessageDigest.getInstance(algoJava(algo));
            try (InputStream in = abrir(url, t); OutputStream out = Files.newOutputStream(part)) {
                t.abierto = in;
                if (t.cancelada) throw new IOException("cancelada mientras se abría");
                byte[] b = new byte[65536];
                for (int n; (n = in.read(b)) > 0; ) { md.update(b, 0, n); out.write(b, 0, n); t.ultimo = System.nanoTime(); }
            } finally {
                t.abierto = null;
            }
            if (t.cancelada) throw new IOException("cancelada (sin avance o plazo agotado)");
            if (!HexFormat.of().formatHex(md.digest()).equalsIgnoreCase(hash)) throw new IOException("hash distinto");
            Files.move(part, dst, StandardCopyOption.REPLACE_EXISTING);
        } finally {
            try { Files.deleteIfExists(part); } catch (Throwable ignorado) { }
        }
    }

    /** Solo https; file:// y http://127.0.0.1 únicamente con -Dneocreate.pruebas=true. */
    static boolean urlPermitida(String u) {
        if (u.startsWith("https://")) return true;
        return PRUEBAS && (u.startsWith("file:") || u.startsWith("http://127.0.0.1") || u.startsWith("http://localhost"));
    }

    static InputStream abrir(String url, Tarea t) throws Exception {
        if (!urlPermitida(url)) throw new IOException("URL no permitida (solo https): " + url);
        if (url.startsWith("file:")) return Files.newInputStream(Path.of(URI.create(url)));
        // El timeout cubre solo la llegada de los encabezados; el cuerpo lo vigila Tarea/vigilante
        HttpResponse<InputStream> r = HTTP.send(HttpRequest.newBuilder(URI.create(url)).header("User-Agent", "NeoCreate-actualizador")
                .timeout(Duration.ofSeconds(60)).build(), HttpResponse.BodyHandlers.ofInputStream());
        if (r.statusCode() != 200) {
            try { r.body().close(); } catch (Throwable ignorado) { }
            throw new IOException("HTTP " + r.statusCode());
        }
        return r.body();
    }

    static String algoJava(String a) { return a.replaceFirst("(?i)sha", "SHA-"); }

    static String hash(Path p, String algo) throws Exception {
        MessageDigest md = MessageDigest.getInstance(algoJava(algo));
        try (InputStream in = Files.newInputStream(p)) {
            byte[] b = new byte[65536];
            for (int n; (n = in.read(b)) > 0; ) md.update(b, 0, n);
        }
        return HexFormat.of().formatHex(md.digest());
    }

    static String esc(String s) { return s.replace("\\", "\\\\").replace("\"", "\\\""); }

    static synchronized void log(String s) {
        try {
            if (log != null) Files.writeString(log, LocalDateTime.now() + " [nucleo] " + s + "\n", StandardCharsets.UTF_8, StandardOpenOption.CREATE, StandardOpenOption.APPEND);
        } catch (Exception ignorado) { }
    }

    /**
     * Progreso: consola del juego + bitácora, y una ventana opcional en un proceso APARTE (clase Ventana) que solo se lanza si hay
     * descargas. Cualquier fallo con la ventana se ignora. Sin ventana en Mac ni en Linux sin pantalla.
     */
    static final class Progreso {
        final boolean permitida = !Boolean.getBoolean("neocreate.sinVentana") && hayPantalla();
        Process proc;
        Writer hijo;
        boolean intentada;
        String ultimoTexto = "";

        static boolean hayPantalla() { // sin GraphicsEnvironment: inicializaría el toolkit dentro del juego
            String os = System.getProperty("os.name", "").toLowerCase();
            if (os.contains("mac")) return false;
            if (os.contains("win")) return true;
            return System.getenv("DISPLAY") != null || System.getenv("WAYLAND_DISPLAY") != null;
        }

        synchronized void poner(String texto, int pct, boolean forzar) {
            if (!texto.equals(ultimoTexto)) { // consola y bitácora
                ultimoTexto = texto;
                System.out.println("[NeoCreate] " + texto);
                log(texto);
            }
            if (forzar) abrirVentana();
            if (hijo == null) return;
            try {
                hijo.write(texto.replace('\n', ' ').replace('\r', ' ') + "|" + pct + "\n");
                hijo.flush();
            } catch (Throwable t) { log("ventana: " + t); matar(); }
        }

        void abrirVentana() {
            if (!permitida || intentada) return;
            intentada = true;
            try {
                Path jar = Path.of(Nucleo.class.getProtectionDomain().getCodeSource().getLocation().toURI());
                boolean win = System.getProperty("os.name", "").toLowerCase().contains("win");
                Path java = Path.of(System.getProperty("java.home"), "bin", win ? "javaw.exe" : "java");
                proc = new ProcessBuilder(java.toString(), "-Xmx64m", "-Djava.awt.headless=false", "-cp", jar.toString(), "mx.neocreate.actualizador.Ventana")
                        .redirectOutput(ProcessBuilder.Redirect.DISCARD).redirectError(ProcessBuilder.Redirect.DISCARD).start();
                hijo = new BufferedWriter(new OutputStreamWriter(proc.getOutputStream(), StandardCharsets.UTF_8));
            } catch (Throwable t) { log("no pude abrir la ventana: " + t); matar(); }
        }

        void mostrar(String texto, int ms) {
            poner(texto, 100, true);
            if (hijo != null) try { Thread.sleep(ms); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
        }

        synchronized void cerrar() {
            if (hijo != null) try { hijo.write("FIN\n"); hijo.flush(); } catch (Throwable ignorado) { }
            matar();
        }

        void matar() {
            try { if (hijo != null) hijo.close(); } catch (Throwable ignorado) { }
            hijo = null;
            if (proc != null) {
                try { if (!proc.waitFor(2, TimeUnit.SECONDS)) proc.destroyForcibly(); } catch (Throwable t) { proc.destroyForcibly(); }
                proc = null;
            }
        }
    }

    /** Parser JSON mínimo: objetos, arreglos, cadenas y literales. Alcanza para cliente.json y el archivo de estado. */
    static final class Json {
        final String s; int i;
        Json(String s) { this.s = s; }
        static Object parse(String s) { return new Json(s.startsWith("\uFEFF") ? s.substring(1) : s).valor(); } // tolera BOM

        void ws() { while (i < s.length() && Character.isWhitespace(s.charAt(i))) i++; }

        Object valor() {
            ws();
            char c = s.charAt(i);
            if (c == '{') {
                Map<String, Object> m = new LinkedHashMap<>();
                i++; ws();
                if (s.charAt(i) == '}') { i++; return m; }
                do { ws(); String k = cadena(); ws(); i++; /* : */ m.put(k, valor()); ws(); } while (s.charAt(i++) == ',');
                return m;
            }
            if (c == '[') {
                List<Object> l = new ArrayList<>();
                i++; ws();
                if (s.charAt(i) == ']') { i++; return l; }
                do { l.add(valor()); ws(); } while (s.charAt(i++) == ',');
                return l;
            }
            if (c == '"') return cadena();
            int j = i;
            while (i < s.length() && ",}] \n\r\t".indexOf(s.charAt(i)) < 0) i++;
            String t = s.substring(j, i); // número o true/false/null: no se usan; se dejan como texto
            return t.equals("null") ? null : t;
        }

        String cadena() {
            StringBuilder b = new StringBuilder();
            i++; // "
            for (char c; (c = s.charAt(i++)) != '"'; ) {
                if (c != '\\') { b.append(c); continue; }
                c = s.charAt(i++);
                switch (c) {
                    case 'n' -> b.append('\n');
                    case 't' -> b.append('\t');
                    case 'r' -> b.append('\r');
                    case 'b' -> b.append('\b');
                    case 'f' -> b.append('\f');
                    case 'u' -> { b.append((char) Integer.parseInt(s.substring(i, i + 4), 16)); i += 4; }
                    default -> b.append(c);
                }
            }
            return b.toString();
        }
    }
}
