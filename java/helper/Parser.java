import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.util.JavacTask;
import com.sun.source.util.Trees;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import javax.tools.Diagnostic;
import javax.tools.DiagnosticCollector;
import javax.tools.JavaCompiler;
import javax.tools.JavaFileObject;
import javax.tools.SimpleJavaFileObject;
import javax.tools.StandardJavaFileManager;
import javax.tools.ToolProvider;

/** Parses one file at a time with the JDK's compiler: no classpath, no analysis. */
final class Parser {
    private final JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
    private final StandardJavaFileManager files = compiler.getStandardFileManager(null, Locale.ROOT, StandardCharsets.UTF_8);
    private final List<String> options = new ArrayList<>(List.of("-proc:none"));

    Parser(List<String> release) {
        options.addAll(release);
    }

    Map<String, Object> measure(String rel, Path path) throws IOException {
        var out = new LinkedHashMap<String, Object>();
        out.put("file", rel);
        String text;
        try {
            text = read(path);
        } catch (IOException e) {
            out.put("error", new ParseError(1, "the file cannot be read (" + e.getClass().getSimpleName() + ")"));
            return out;
        }
        out.put("lines", lineCount(text));
        var parsed = parse(path.getFileName().toString(), text);
        if (parsed.error() != null) {
            out.put("error", parsed.error());
            return out;
        }
        var source = new SourceFile(text, parsed.unit(), Trees.instance(parsed.task()));
        new FileFacts(source, new Snippets(this::unit)).addTo(out);
        return out;
    }

    /** A unit and the task that parsed it, or why it does not parse. */
    private record Parsed(JavacTask task, CompilationUnitTree unit, ParseError error) {
    }

    private Parsed parse(String name, String text) throws IOException {
        var errors = new DiagnosticCollector<JavaFileObject>();
        var task = (JavacTask) compiler.getTask(null, files, errors, options, null, List.of(new Text(name, text)));
        var units = new ArrayList<CompilationUnitTree>();
        task.parse().forEach(units::add);
        var error = firstError(errors);
        return new Parsed(task, error == null ? units.get(0) : null, error);
    }

    /** The unit of a snippet, or null when it does not parse. */
    private CompilationUnitTree unit(String text) {
        try {
            return parse("Snippet.java", text).unit();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    /** The source without a byte order mark, every line ending a newline. */
    private static String read(Path path) throws IOException {
        var text = new String(Files.readAllBytes(path), StandardCharsets.UTF_8);
        if (text.startsWith("\uFEFF")) {
            text = text.substring(1);
        }
        return text.replace("\r\n", "\n").replace('\r', '\n');
    }

    private static int lineCount(String text) {
        int lines = (int) text.chars().filter(c -> c == '\n').count();
        return text.isEmpty() || text.endsWith("\n") ? lines : lines + 1;
    }

    private static ParseError firstError(DiagnosticCollector<JavaFileObject> errors) {
        return errors.getDiagnostics().stream()
                .filter(d -> d.getKind() == Diagnostic.Kind.ERROR)
                .findFirst()
                .map(d -> new ParseError((int) Math.max(d.getLineNumber(), 1), d.getMessage(Locale.ROOT)))
                .orElse(null);
    }

    record ParseError(int line, String msg) {
    }

    /** A source held in memory, so that any file name and encoding parse. */
    private static final class Text extends SimpleJavaFileObject {
        private final String content;

        Text(String name, String content) {
            super(URI.create("string:///" + name.replaceAll("[^A-Za-z0-9_.-]", "_")), Kind.SOURCE);
            this.content = content;
        }

        @Override
        public CharSequence getCharContent(boolean ignoreEncodingErrors) {
            return content;
        }
    }
}
