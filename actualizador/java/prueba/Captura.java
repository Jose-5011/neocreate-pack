import java.awt.*;
import java.awt.image.BufferedImage;
import java.io.File;
import javax.imageio.ImageIO;
import javax.swing.*;
import mx.neocreate.actualizador.Ventana;

/** Pinta el contenido de la ventana de progreso en imágenes, sin pantalla. */
public class Captura {
    public static void main(String[] a) throws Exception {
        pintar(a[0], "ventana-bajando", "Bajando 7 de 24: create-aeronautics…", 29, 420);
        pintar(a[0], "ventana-listo", "Listo: 24 nuevos, 1 quitados", 100, 420);
        pintar(a[0], "ventana-aviso", "Este perfil tiene NeoForge 21.1.200; el pack pide 21.1.269. Vuelve a correr el instalador.", 100, 420);
    }

    static void pintar(String dir, String nombre, String texto, int pct, int ancho) throws Exception {
        JLabel estado = new JLabel();
        JProgressBar barra = new JProgressBar(0, 100);
        JPanel p = Ventana.panel(estado, barra);
        estado.setText(Ventana.texto(texto));
        barra.setValue(pct);
        p.setSize(ancho, 140);
        acomodar(p);
        BufferedImage img = new BufferedImage(ancho * 2, 280, BufferedImage.TYPE_INT_RGB);
        Graphics2D g = img.createGraphics();
        g.scale(2, 2);
        g.setRenderingHint(RenderingHints.KEY_TEXT_ANTIALIASING, RenderingHints.VALUE_TEXT_ANTIALIAS_ON);
        p.printAll(g);
        g.dispose();
        ImageIO.write(img, "png", new File(dir, nombre + ".png"));
    }

    static void acomodar(Container c) { // sin ventana nadie llama a layout
        c.doLayout();
        for (Component h : c.getComponents()) if (h instanceof Container k) acomodar(k);
    }
}
