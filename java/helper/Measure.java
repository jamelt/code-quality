import java.io.BufferedReader;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/**
 * Reads "rel TAB path" lines on stdin and prints one JSON document of facts
 * about each file. It only measures: code-quality applies the limits.
 */
public final class Measure {
    private Measure() {
    }

    public static void main(String[] args) throws IOException {
        var input = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        var parser = new Parser(List.of(args));
        var files = new ArrayList<Map<String, Object>>();
        for (String line = input.readLine(); line != null; line = input.readLine()) {
            int tab = line.indexOf('\t');
            files.add(parser.measure(line.substring(0, tab), Path.of(line.substring(tab + 1))));
        }
        var out = new PrintStream(new FileOutputStream(FileDescriptor.out), true, StandardCharsets.UTF_8);
        out.print(Json.write(Map.of("files", files)));
    }
}
