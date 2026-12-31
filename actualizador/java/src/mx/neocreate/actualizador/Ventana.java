package mx.neocreate.actualizador;

import java.awt.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import javax.swing.*;
import javax.swing.border.EmptyBorder;
import javax.swing.plaf.basic.BasicProgressBarUI;

/**
 * Ventana de progreso. Corre en su PROPIO proceso (lo lanza Nucleo): tocar AWT dentro del proceso del juego
 * rompe a Minecraft, que fija java.awt.headless=true después de nuestro premain.
 * Protocolo por stdin, una línea cada vez: "texto|pct" o "FIN". Si stdin se cierra (el juego murió), se cierra sola.
 */
public final class Ventana {
    static final Color PETROLEO = new Color(0x173C47), COBRE = new Color(0xB5651D), BRASA = new Color(0xFF7A1F), CREMA = new Color(0xF3EAD9), ACERO = new Color(0xC9D1D6);

    /** Contenido de la ventana, sin abrir nada (prueba/Captura.java lo pinta en una imagen). */
    public static JPanel panel(JLabel estado, JProgressBar barra) {
        Font base = new JLabel().getFont();
        JLabel neo = new JLabel("Neo"), create = new JLabel("Create");
        neo.setForeground(CREMA);
        create.setForeground(BRASA);
        JPanel titulo = new JPanel(new FlowLayout(FlowLayout.LEFT, 0, 0));
        titulo.setOpaque(false);
        for (JLabel l : new JLabel[]{neo, create}) { l.setFont(base.deriveFont(Font.BOLD, 22f)); titulo.add(l); }
        JPanel raya = new JPanel(); // detalle cobre bajo el título
        raya.setBackground(COBRE);
        raya.setPreferredSize(new Dimension(40, 2));
        JPanel cabeza = new JPanel(new BorderLayout(0, 6));
        cabeza.setOpaque(false);
        cabeza.add(titulo, BorderLayout.CENTER);
        cabeza.add(raya, BorderLayout.SOUTH);
        estado.setVerticalAlignment(SwingConstants.TOP); // así caben dos líneas
        estado.setForeground(ACERO);
        estado.setFont(base.deriveFont(Font.PLAIN, 13f));
        barra.setUI(new BasicProgressBarUI());
        barra.setForeground(BRASA);
        barra.setBackground(new Color(0x0E2831)); // petróleo más oscuro
        barra.setBorderPainted(false);
        barra.setPreferredSize(new Dimension(380, 12));
        JPanel p = new JPanel(new BorderLayout(0, 10));
        p.setBackground(PETROLEO);
        p.setBorder(new EmptyBorder(16, 20, 18, 20));
        p.add(cabeza, BorderLayout.NORTH);
        p.add(estado, BorderLayout.CENTER);
        p.add(barra, BorderLayout.SOUTH);
        return p;
    }

    /** HTML para que un aviso largo pase a la segunda línea en vez de cortarse con "…". */
    public static String texto(String t) {
        return "<html>" + t.replace("&", "&amp;").replace("<", "&lt;") + "</html>";
    }

    public static void main(String[] args) throws Exception {
        JLabel estado = new JLabel(" ");
        JProgressBar barra = new JProgressBar(0, 100);
        SwingUtilities.invokeAndWait(() -> {
            JFrame f = new JFrame("NeoCreate");
            f.setUndecorated(true);
            f.setContentPane(panel(estado, barra));
            f.setSize(420, 140);
            f.setLocationRelativeTo(null);
            f.setAlwaysOnTop(true);
            f.setVisible(true);
        });
        try (BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8))) {
            for (String l; (l = in.readLine()) != null && !l.equals("FIN"); ) {
                int k = l.lastIndexOf('|'), pct = 0;
                try { pct = Integer.parseInt(l.substring(k + 1).trim()); } catch (RuntimeException e) { k = l.length(); }
                String t = k < 0 ? l : l.substring(0, k);
                int pc = Math.max(0, Math.min(100, pct));
                SwingUtilities.invokeLater(() -> { estado.setText(texto(t)); barra.setValue(pc); });
            }
        }
        System.exit(0); // FIN o stdin cerrado: los hilos de Swing no deben mantener vivo el proceso
    }
}
