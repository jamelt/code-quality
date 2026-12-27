import java.util.ArrayList;
import java.util.List;
import java.util.TreeMap;
import java.util.function.Predicate;
import java.util.regex.Pattern;

/**
 * Comment blocks that are only Java code: left behind instead of deleted. A
 * block that mixes prose and code explains something and is left alone.
 */
final class Commented {
    private static final Pattern NOT_CODE = Pattern.compile(
            "^(TODO|FIXME|XXX|NOTE|BUG|HACK|noinspection|NOPMD|CHECKSTYLE|@formatter|\\$NON-NLS)");
    private final SourceFile source;
    private final Predicate<String> isCode;

    Commented(SourceFile source, Predicate<String> isCode) {
        this.source = source;
        this.isCode = isCode;
    }

    /** A run of commented-out lines. */
    record Run(int line, int end) {
    }

    List<Run> runs() {
        var out = new ArrayList<Run>();
        for (var group : groups()) {
            var found = codeIn(group);
            long code = found.stream().mapToLong(List::size).sum();
            if (code >= group.stream().filter(Commented::meaningful).count()) {
                found.forEach(run -> out.add(new Run(run.get(0).line(), run.get(run.size() - 1).line())));
            }
        }
        return out;
    }

    /** Adjacent lines that hold only comments, examples in Javadoc dropped. */
    private List<List<Notes.Line>> groups() {
        var lines = new TreeMap<Integer, Notes.Line>();
        boolean example = false;
        for (var line : new Notes(source).lines()) {
            example |= line.text().contains("<pre>");
            var text = example ? "" : line.text().strip();
            example &= !line.text().contains("</pre>");
            if (source.holdsOnlyComment(line.line())) {
                lines.merge(line.line(), new Notes.Line(line.line(), text, ""), (first, next) -> first);
            }
        }
        var out = new ArrayList<List<Notes.Line>>();
        int last = -1;
        for (var line : lines.values()) {
            if (line.line() != last + 1) {
                out.add(new ArrayList<>());
            }
            out.get(out.size() - 1).add(line);
            last = line.line();
        }
        return out;
    }

    private static boolean meaningful(Notes.Line line) {
        return !line.text().isEmpty() && !NOT_CODE.matcher(line.text()).find();
    }

    /** The blank-separated blocks that parse as code, or their lines that do. */
    private List<List<Notes.Line>> codeIn(List<Notes.Line> group) {
        var out = new ArrayList<List<Notes.Line>>();
        for (var block : split(group, Commented::meaningful)) {
            if (isCode.test(String.join("\n", block.stream().map(Notes.Line::text).toList()))) {
                out.add(block);
            } else {
                out.addAll(split(block, line -> isCode.test(line.text())));
            }
        }
        return out;
    }

    /** The runs of lines keep accepts. */
    private static List<List<Notes.Line>> split(List<Notes.Line> lines, Predicate<Notes.Line> keep) {
        var out = new ArrayList<List<Notes.Line>>();
        var run = new ArrayList<Notes.Line>();
        for (var line : lines) {
            if (keep.test(line)) {
                run.add(line);
            } else if (!run.isEmpty()) {
                out.add(run);
                run = new ArrayList<>();
            }
        }
        if (!run.isEmpty()) {
            out.add(run);
        }
        return out;
    }
}
