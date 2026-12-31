package mx.neocreate.arranque;

import cpw.mods.modlauncher.api.*;
import java.lang.management.ManagementFactory;
import java.util.*;
import mx.neocreate.lanzadera.Lanzadera;

/**
 * Arranca el actualizador desde la carpeta mods, sin argumentos de Java: CurseForge borra los que se escriben en su archivo.
 * NeoForge carga este servicio antes de buscar mods, así que los que se bajan aquí ya entran en este mismo arranque.
 */
public final class Arranque implements ITransformationService {
    @Override public String name() { return "neocreate_arranque"; }

    @Override public void onLoad(IEnvironment env, Set<String> otros) {
        try {
            // Los perfiles oficial y Prism ya traen la lanzadera como -javaagent: no repetir.
            for (String a : ManagementFactory.getRuntimeMXBean().getInputArguments())
                if (a.startsWith("-javaagent:") && a.contains("neocreate-actualizador")) return;
        } catch (Throwable ignorado) { }
        Lanzadera.premain(null, null); // atrapa todo: nunca debe tumbar el juego
    }

    @Override public void initialize(IEnvironment env) { }
    @Override public List<? extends ITransformer<?>> transformers() { return List.of(); }
}
